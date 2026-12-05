# math/rand/v2: Pseudo-Random Numbers Done Right

> Go version used: `go1.26.3`. `math/rand/v2` exists since Go 1.22. `wg.Go` in the example needs Go 1.25+, and `crypto/rand.Text` needs Go 1.24+.

## Why learn this

Random numbers show up in ordinary backend code far more often than in games:

- **Retry backoff with jitter** so thousands of clients do not retry at the same instant (`breakcircut` already uses `rand.Float64`/`rand.IntN`).
- **Load balancing**: pick a random backend, or "power of two choices".
- **Sampling**: log or trace only 1% of requests, A/B test buckets, reservoir sampling.
- **Tests and simulations**: random inputs that must be **reproducible** when a test fails.
- **Shuffling** work to avoid hot spots.

Go 1.22 added `math/rand/v2`, the first "v2" package in the standard library. It fixes old v1 mistakes: a global source seeded with `1`, the confusing `Seed`, a slow locked global, biased helpers and odd names (`Int63n`).

Docs: https://pkg.go.dev/math/rand/v2 · Design blog post: https://go.dev/blog/randv2 · Proposal: https://go.dev/issue/61716

## Core concepts

### 1. Top-level functions: already seeded, concurrency-safe

```go
n := rand.IntN(10)   // [0, 10)
f := rand.Float64()  // [0.0, 1.0)
d := rand.N(time.Second) // random time.Duration in [0, 1s)
```

- There is **no `Seed` function** in v2. The runtime seeds the global generator from OS randomness at startup, so every run differs.
- Top-level functions are safe for concurrent use. Under the hood they call into the runtime's per-thread (per-M) ChaCha8 generator (`runtime.rand`), so there is no global mutex. This is an implementation detail described in https://go.dev/blog/chacha8rand, not an API guarantee.
- For comparison, v1's `math/rand.Seed` is deprecated, and as of Go 1.24 it is a no-op unless you set `GODEBUG=randseednop=0` (see `go doc math/rand.Seed`).

### 2. Reproducible sequences: your own `*rand.Rand`

```go
r := rand.New(rand.NewPCG(1, 2))      // PCG: 128-bit state, fast
var seed [32]byte
c := rand.New(rand.NewChaCha8(seed))  // ChaCha8: 32-byte seed
```

- A `Source` is just `interface{ Uint64() uint64 }`. `Rand` wraps it and adds `IntN`, `Float64`, `Perm`, `Shuffle`, etc.
- Same seed -> same sequence. Use this in tests and simulations, and **log the seed** so a failing run can be replayed.
- **`*rand.Rand` is not safe for concurrent use** (package doc: "Both types should be used by a single goroutine at a time"). Give each goroutine its own generator, seeded e.g. with `NewPCG(base, workerID)`.
- Uncertain: I could not find an explicit promise in the package docs that the exact numbers a given seed produces stay identical across all future Go releases. The values printed below were checked on go1.26.3. If you store "golden" random outputs in tests, keep that in mind.

### 3. Generic `N` and the new names

```go
func N[Int intType](n Int) Int
```

`N` works for any integer type, including named ones like `time.Duration`. So `rand.N(backoff)` gives a jittered sleep without casting through `int64`.

v1 -> v2 renames: `Intn` -> `IntN`, `Int31n` -> `Int32N`, `Int63` -> `Int64`, `Int63n` -> `Int64N`. `Read` was removed (use `crypto/rand.Read`). New: `UintN`, `Uint32N`, `Uint64N`.

### 4. Unbiased bounded integers

`r.Uint64() % n` is **biased** when `n` does not evenly divide 2^64. The easy-to-see version: map the 256 byte values onto `0..99` with `% 100`. Values `0..55` get 3 bytes each and `56..99` only 2, so the low values are 1.5x more likely.

`IntN`/`N` avoid this with Lemire's multiply-and-reject method (https://arxiv.org/abs/1805.10941): it uses a 128-bit multiply and occasionally draws again, so every value in `[0, n)` is equally likely. Always use `IntN(n)` instead of `%`.

### 5. Panics and non-crypto output

- `IntN(n)`, `N(n)`, etc. **panic** when `n <= 0` ("invalid argument to IntN").
- The package doc says outputs "might be easily predictable regardless of how it's seeded". Even though ChaCha8 is a cryptographic algorithm, `math/rand/v2` is not the API for secrets. Use `crypto/rand`: `crypto/rand.Text()` (Go 1.24+) returns a base32 string with at least 128 bits of randomness, and `crypto/rand.Read` fills bytes.

## Full example

`main.go` in this directory. Run it with:

```bash
go run .
```

Expected output (sections 2 to 7 use fixed seeds, so they are deterministic; sections 1, 3's last line and 9 only print properties because their values change every run):

```text
== 1. top-level functions ==
two Uint64 calls differ: true
IntN(10) in [0,10): true
Float64 in [0,1): true

== 2. reproducible generators ==
PCG(1,2)  : [76 61 78 79 23]
PCG(1,2)  : [76 61 78 79 23] equal: true
PCG(1,3)  : [56 69 99 93 56]
ChaCha8   : [79 57 64 61 77]

== 3. generic N and jittered backoff ==
attempt 0: max 100ms  sleep 96ms
attempt 1: max 200ms  sleep 4ms
attempt 2: max 400ms  sleep 304ms
attempt 3: max 800ms  sleep 120ms
rand.N(time.Second) in [0,1s): true

== 4. modulo bias ==
byte % 100 -> value 0 hit 3 times, value 99 hit 2 times
values 0..55 are 1.5x more likely than 56..99
IntN(100): P(v<56) = 0.560 (ideal 0.560)

== 5. Shuffle and Perm ==
shuffled: [C A D B E F]
Perm(6) : [5 0 1 3 2 4]

== 6. one *rand.Rand per goroutine ==
worker 0: [749 344 958]
worker 1: [468 200 871]
worker 2: [169 768 34]

== 7. weighted pick ==
common want 70%  got 70.0%
rare   want 25%  got 25.0%
epic   want  5%  got 5.0%

== 8. n <= 0 panics ==
IntN(0) panicked: invalid argument to IntN
IntN(-5) panicked: invalid argument to IntN

== 9. crypto/rand for secrets ==
crypto/rand.Text length: 26 uppercase base32: true
```

## Common pitfalls

1. **Looking for `Seed` to get reproducibility.** v2 has no `Seed`, and v1's `rand.Seed(42)` silently does nothing since Go 1.24. If you need the same numbers twice, create `rand.New(rand.NewPCG(seed1, seed2))` and pass that `*rand.Rand` around.
2. **Sharing one `*rand.Rand` between goroutines.** It has no internal lock, so concurrent calls are a data race (`go run -race` reports it) and can corrupt the generator state. Use the top-level functions, one generator per goroutine, or protect it with a mutex.
3. **Using `math/rand` for secrets, or `%` for ranges.** Session IDs, password-reset tokens and API keys must come from `crypto/rand`. And `Uint64() % n` is biased; `IntN(n)` is not. Also remember `IntN(0)` panics, so guard empty slices before `items[rand.IntN(len(items))]`.

## Exercise (no answer given)

Implement **reservoir sampling** (Algorithm R):

```go
func Sample[T any](r *rand.Rand, stream iter.Seq[T], k int) []T
```

- Read the stream once, without knowing its length, and return `k` items chosen uniformly at random.
- Use the `*rand.Rand` you are given, so a test with `rand.NewPCG(1, 1)` always returns the same result.
- Verify uniformity: sample `k = 3` from `0..9` 100,000 times and check that every number is chosen about 30% of the time.
- Bonus: what should happen when the stream has fewer than `k` items, or when `k <= 0`? Make sure your code cannot call `IntN(0)`.

## Suggested directory name

`math_rand_v2`
