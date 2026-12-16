package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// childEnv switches the program into "crash on purpose" mode for section 9.
const childEnv = "SYNC_WAITGROUP_CHILD"

func main() {
	if os.Getenv(childEnv) == "1" {
		crashingChild()
		return
	}

	demoBasics()
	demoAddBeforeGo()
	demoNegativeCounter()
	demoPointer()
	demoReuse()
	demoCollect()
	demoSemaphore()
	demoErrors()
	demoPanicInGo()
}

// ---------- 1. Add/Done/Wait and Go 1.25 wg.Go ----------

func square(n int) int { return n * n }

func demoBasics() {
	fmt.Println("== 1. Add/Done/Wait vs wg.Go ==")

	// Classic form: Add(1) before the go statement, defer Done inside.
	var wg sync.WaitGroup
	classic := make([]int, 5)
	for i := range classic {
		wg.Add(1)
		go func() {
			defer wg.Done()
			classic[i] = square(i + 1)
		}()
	}
	wg.Wait()
	fmt.Println("classic Add/Done:", classic)

	// Go 1.25+: wg.Go does Add(1), starts the goroutine and calls Done for you.
	var wg2 sync.WaitGroup
	modern := make([]int, 5)
	for i := range modern {
		wg2.Go(func() { modern[i] = square(i + 1) })
	}
	wg2.Wait()
	fmt.Println("wg.Go:           ", modern)

	// A goroutine started by Go may itself call Go: the counter is > 0 then.
	var wg3 sync.WaitGroup
	var nodes atomic.Int32
	var visit func(depth int)
	visit = func(depth int) {
		nodes.Add(1)
		if depth == 3 {
			return
		}
		for range 2 {
			wg3.Go(func() { visit(depth + 1) })
		}
	}
	wg3.Go(func() { visit(0) })
	wg3.Wait()
	fmt.Println("nested wg.Go visited nodes:", nodes.Load())

	// Wait on a zero counter returns immediately.
	var empty sync.WaitGroup
	empty.Wait()
	fmt.Println("Wait on an empty WaitGroup returns immediately")
	fmt.Println()
}

// ---------- 2. Add must happen before the go statement ----------

func demoAddBeforeGo() {
	fmt.Println("== 2. Add inside the goroutine is a bug ==")

	// WRONG: the goroutine calls Add itself. Here we force the worst case
	// (the goroutine has not been scheduled yet) with a gate channel,
	// so the outcome is deterministic.
	var wg sync.WaitGroup
	var ran atomic.Bool
	gate := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		<-gate
		wg.Add(1) // too late: Wait may already have returned
		defer wg.Done()
		ran.Store(true)
		close(finished)
	}()
	wg.Wait() // counter is still 0 -> returns at once
	fmt.Println("wrong: Wait returned, worker ran =", ran.Load())
	close(gate)
	<-finished // clean up the demo goroutine

	// RIGHT: Add happens before the go statement, so Wait sees counter 1.
	var wg2 sync.WaitGroup
	var ran2 atomic.Bool
	gate2 := make(chan struct{})
	wg2.Add(1)
	go func() {
		defer wg2.Done()
		<-gate2
		ran2.Store(true)
	}()
	close(gate2)
	wg2.Wait()
	fmt.Println("right: Wait returned, worker ran =", ran2.Load())
	fmt.Println()
}

// ---------- 3. negative counter ----------

// catch runs f and returns the recovered panic message (or "no panic").
func catch(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	f()
	return "no panic"
}

func demoNegativeCounter() {
	fmt.Println("== 3. negative counter panics ==")
	fmt.Println("extra Done:", catch(func() {
		var wg sync.WaitGroup
		wg.Add(1)
		wg.Done()
		wg.Done()
	}))
	fmt.Println("Add(-2) after Add(1):", catch(func() {
		var wg sync.WaitGroup
		wg.Add(1)
		wg.Add(-2)
	}))
	fmt.Println("balanced Add(3)/Add(-3):", catch(func() {
		var wg sync.WaitGroup
		wg.Add(3)
		wg.Add(-3)
		wg.Wait()
	}))
	fmt.Println()
}

// ---------- 4. pass *sync.WaitGroup, never a copy ----------

// worker receives a pointer; a sync.WaitGroup parameter (by value) would be
// flagged by `go vet` (copylocks) and its Done would hit the copy.
func worker(id int, wg *sync.WaitGroup, out []string) {
	defer wg.Done()
	out[id] = fmt.Sprintf("w%d", id)
}

type tracker struct {
	wg   sync.WaitGroup // embed by value in a struct, use the struct by pointer
	jobs atomic.Int32
}

func (t *tracker) spawn(f func()) {
	t.jobs.Add(1)
	t.wg.Go(f)
}

func demoPointer() {
	fmt.Println("== 4. *sync.WaitGroup ==")
	var wg sync.WaitGroup
	out := make([]string, 3)
	for i := range out {
		wg.Add(1)
		go worker(i, &wg, out)
	}
	wg.Wait()
	fmt.Println("workers:", out)

	t := &tracker{}
	for range 4 {
		t.spawn(func() {})
	}
	t.wg.Wait()
	fmt.Println("tracker jobs:", t.jobs.Load())
	fmt.Println()
}

// ---------- 5. reuse after Wait returns ----------

func demoReuse() {
	fmt.Println("== 5. reuse after Wait ==")
	var wg sync.WaitGroup
	var total atomic.Int64
	for round := 1; round <= 3; round++ {
		for i := 1; i <= 4; i++ {
			wg.Go(func() { total.Add(int64(round * i)) })
		}
		wg.Wait() // the next round's Go calls happen after this returns
		fmt.Printf("round %d done, running total %d\n", round, total.Load())
	}
	fmt.Println()
}

// ---------- 6. collecting results without data races ----------

func demoCollect() {
	fmt.Println("== 6. collecting results ==")
	words := []string{"go", "wait", "group", "sync", "done"}

	// (a) one slot per goroutine: no lock needed, order is preserved.
	lens := make([]int, len(words))
	var wg sync.WaitGroup
	for i, w := range words {
		wg.Go(func() { lens[i] = len(w) })
	}
	wg.Wait()
	fmt.Println("index slots:", lens)

	// (b) shared map guarded by a mutex.
	var mu sync.Mutex
	upper := map[string]string{}
	for _, w := range words {
		wg.Go(func() {
			u := strings.ToUpper(w)
			mu.Lock()
			upper[w] = u
			mu.Unlock()
		})
	}
	wg.Wait()
	keys := make([]string, 0, len(upper))
	for k := range upper {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fmt.Print("mutex map:  ")
	for _, k := range keys {
		fmt.Printf(" %s=%s", k, upper[k])
	}
	fmt.Println()

	// (c) channel closed by a separate goroutine after Wait.
	results := make(chan string)
	for _, w := range words {
		wg.Go(func() { results <- w + "!" })
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	var got []string
	for r := range results {
		got = append(got, r)
	}
	slices.Sort(got) // arrival order is random
	fmt.Println("channel:    ", got)
	fmt.Println()
}

// ---------- 7. bounding concurrency with a semaphore channel ----------

func demoSemaphore() {
	fmt.Println("== 7. semaphore-bounded concurrency ==")
	const limit, tasks = 3, 10
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	var inFlight, maxSeen, done atomic.Int32
	for range tasks {
		wg.Go(func() {
			sem <- struct{}{} // acquire
			defer func() { <-sem }()

			n := inFlight.Add(1)
			for {
				m := maxSeen.Load()
				if n <= m || maxSeen.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			inFlight.Add(-1)
			done.Add(1)
		})
	}
	wg.Wait()
	fmt.Printf("tasks done: %d, max in flight <= %d: %v\n", done.Load(), limit, maxSeen.Load() <= limit)
	fmt.Println()
}

// ---------- 8. WaitGroup carries no errors ----------

func check(n int) error {
	if n%3 == 0 {
		return fmt.Errorf("item %d: divisible by 3", n)
	}
	return nil
}

func demoErrors() {
	fmt.Println("== 8. no error propagation ==")
	items := []int{1, 2, 3, 4, 5, 6}
	errs := make([]error, len(items)) // one slot per goroutine
	var wg sync.WaitGroup
	for i, n := range items {
		wg.Go(func() { errs[i] = check(n) })
	}
	wg.Wait() // waits for ALL goroutines, even after the first failure
	fmt.Println("joined errors:")
	fmt.Println(errors.Join(errs...))
	fmt.Println()
}

// ---------- 9. a panic inside wg.Go still crashes the program ----------

// crashingChild runs in a child process: the panic is fatal, Wait never returns.
func crashingChild() {
	var wg sync.WaitGroup
	wg.Go(func() { panic("boom") })
	wg.Wait()
	fmt.Println("unreachable")
}

// safeGo converts a panic in f into an error instead of crashing.
func safeGo(wg *sync.WaitGroup, f func(), errp *error) {
	wg.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				*errp = fmt.Errorf("recovered: %v", r)
			}
		}()
		f()
	})
}

func demoPanicInGo() {
	fmt.Println("== 9. panic inside wg.Go ==")
	exe, err := os.Executable()
	if err != nil {
		fmt.Println("os.Executable:", err)
		return
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), childEnv+"=1")
	var stderr, stdout bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stdout
	runErr := cmd.Run()
	first, _, _ := strings.Cut(stderr.String(), "\n")
	var exitErr *exec.ExitError
	code := -1
	if errors.As(runErr, &exitErr) {
		code = exitErr.ExitCode()
	}
	fmt.Printf("child stderr: %q\n", strings.TrimSpace(first))
	fmt.Printf("child exit code: %d, printed %q\n", code, stdout.String())

	var wg sync.WaitGroup
	var perr error
	safeGo(&wg, func() { panic("boom") }, &perr)
	wg.Wait()
	fmt.Println("with recover inside f:", perr)
}
