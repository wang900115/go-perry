// Package main demonstrates math/rand/v2: auto-seeded top-level functions,
// reproducible generators with PCG and ChaCha8, the generic N function,
// unbiased bounded integers, Shuffle/Perm, per-goroutine generators, and
// why security tokens must come from crypto/rand instead.
package main

import (
	crand "crypto/rand"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

func main() {
	topLevel()
	reproducible()
	genericN()
	moduloBias()
	shuffleAndPerm()
	perGoroutine()
	weightedPick()
	panics()
	secureTokens()
}

// 1. Top-level functions: seeded by the runtime, safe for concurrent use,
// and there is no Seed function in v2.
func topLevel() {
	fmt.Println("== 1. top-level functions ==")
	a, b := rand.Uint64(), rand.Uint64()
	fmt.Println("two Uint64 calls differ:", a != b)
	n := rand.IntN(10)
	fmt.Println("IntN(10) in [0,10):", n >= 0 && n < 10)
	f := rand.Float64()
	fmt.Println("Float64 in [0,1):", f >= 0 && f < 1)
	fmt.Println()
}

// 2. Reproducible sequences: build your own *rand.Rand from a seeded Source.
func reproducible() {
	fmt.Println("== 2. reproducible generators ==")
	r1 := rand.New(rand.NewPCG(1, 2))
	r2 := rand.New(rand.NewPCG(1, 2))
	s1 := []int{r1.IntN(100), r1.IntN(100), r1.IntN(100), r1.IntN(100), r1.IntN(100)}
	s2 := []int{r2.IntN(100), r2.IntN(100), r2.IntN(100), r2.IntN(100), r2.IntN(100)}
	fmt.Println("PCG(1,2)  :", s1)
	fmt.Println("PCG(1,2)  :", s2, "equal:", slices.Equal(s1, s2))

	r3 := rand.New(rand.NewPCG(1, 3))
	fmt.Println("PCG(1,3)  :", []int{r3.IntN(100), r3.IntN(100), r3.IntN(100), r3.IntN(100), r3.IntN(100)})

	var seed [32]byte
	copy(seed[:], "go-perry chacha8 demo seed......")
	c := rand.New(rand.NewChaCha8(seed))
	fmt.Println("ChaCha8   :", []int{c.IntN(100), c.IntN(100), c.IntN(100), c.IntN(100), c.IntN(100)})
	fmt.Println()
}

// 3. rand.N works with any integer type, including time.Duration.
func genericN() {
	fmt.Println("== 3. generic N and jittered backoff ==")
	r := rand.New(rand.NewPCG(7, 7))
	base := 100 * time.Millisecond
	for attempt := range 4 {
		backoff := base << attempt
		// "Full jitter": sleep a random duration in [0, backoff).
		// Top-level rand.N(backoff) does the same with the global source.
		jitter := time.Duration(r.Int64N(int64(backoff)))
		fmt.Printf("attempt %d: max %-6v sleep %v\n", attempt, backoff, jitter.Round(time.Millisecond))
	}
	d := rand.N(time.Second)
	fmt.Println("rand.N(time.Second) in [0,1s):", d >= 0 && d < time.Second)
	fmt.Println()
}

// 4. Why IntN exists: x % n is biased unless n divides the range evenly.
func moduloBias() {
	fmt.Println("== 4. modulo bias ==")
	// Map every possible byte value (0..255) to 0..99 with %.
	counts := make([]int, 100)
	for b := range 256 {
		counts[b%100]++
	}
	fmt.Println("byte % 100 -> value 0 hit", counts[0], "times, value 99 hit", counts[99], "times")
	fmt.Println("values 0..55 are 1.5x more likely than 56..99")

	// IntN uses an unbiased method (rejection), so each bucket is fair.
	r := rand.New(rand.NewPCG(42, 42))
	const trials = 300_000
	var low, high int
	for range trials {
		if v := r.IntN(100); v < 56 {
			low++
		} else {
			high++
		}
	}
	fmt.Printf("IntN(100): P(v<56) = %.3f (ideal 0.560)\n", float64(low)/trials)
	fmt.Println()
}

// 5. Shuffle and Perm.
func shuffleAndPerm() {
	fmt.Println("== 5. Shuffle and Perm ==")
	r := rand.New(rand.NewPCG(3, 4))
	cards := []string{"A", "B", "C", "D", "E", "F"}
	r.Shuffle(len(cards), func(i, j int) { cards[i], cards[j] = cards[j], cards[i] })
	fmt.Println("shuffled:", cards)
	fmt.Println("Perm(6) :", r.Perm(6))
	fmt.Println()
}

// 6. *rand.Rand is NOT safe for concurrent use: give each goroutine its own.
func perGoroutine() {
	fmt.Println("== 6. one *rand.Rand per goroutine ==")
	results := make([][]int, 3)
	var wg sync.WaitGroup
	for w := range 3 {
		wg.Go(func() {
			// Derive a distinct, reproducible seed per worker.
			r := rand.New(rand.NewPCG(2026, uint64(w)))
			for range 3 {
				results[w] = append(results[w], r.IntN(1000))
			}
		})
	}
	wg.Wait()
	for w, res := range results {
		fmt.Printf("worker %d: %v\n", w, res)
	}
	fmt.Println()
}

// 7. Weighted random choice using a cumulative sum.
func weightedPick() {
	fmt.Println("== 7. weighted pick ==")
	items := []string{"common", "rare", "epic"}
	weights := []int{70, 25, 5}
	total := 0
	for _, w := range weights {
		total += w
	}
	r := rand.New(rand.NewPCG(9, 9))
	counts := map[string]int{}
	const trials = 100_000
	for range trials {
		x := r.IntN(total) // [0, total)
		for i, w := range weights {
			if x < w {
				counts[items[i]]++
				break
			}
			x -= w
		}
	}
	for i, it := range items {
		fmt.Printf("%-6s want %2d%%  got %.1f%%\n", it, weights[i], 100*float64(counts[it])/trials)
	}
	fmt.Println()
}

// 8. IntN and N panic on n <= 0.
func panics() {
	fmt.Println("== 8. n <= 0 panics ==")
	for _, n := range []int{0, -5} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					fmt.Printf("IntN(%d) panicked: %v\n", n, p)
				}
			}()
			_ = rand.IntN(n)
		}()
	}
	fmt.Println()
}

// 9. Security-sensitive values come from crypto/rand, never math/rand.
func secureTokens() {
	fmt.Println("== 9. crypto/rand for secrets ==")
	tok := crand.Text() // Go 1.24+: base32 text with at least 128 bits of randomness (26 chars today)
	fmt.Println("crypto/rand.Text length:", len(tok), "uppercase base32:", strings.ToUpper(tok) == tok)
}
