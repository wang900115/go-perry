# sync.WaitGroup: Waiting for Goroutines Correctly

> Go version used: `go1.26.3`. `WaitGroup.Go` was added in Go 1.25; everything else works on any Go version.

## Why learn this

`sync.WaitGroup` is the most common way to say "start N goroutines and wait until they are all done":

- Fan-out work such as fetching several URLs, resizing images or processing files in parallel
- Graceful shutdown: wait for in-flight handlers or background loops to finish
- Tests that start goroutines and must not return before they end

It looks trivial, but most WaitGroup bugs come from a few rules: when to call `Add`, never copying it, and what it does **not** do (errors, cancellation, panics).
This topic stays on WaitGroup itself; `errgroup`, `worker_pool`, `goroutine_mutex` and `sync_atomic` cover the neighbouring tools.

Docs: https://pkg.go.dev/sync#WaitGroup

## Core concepts

### 1. The contract

- `Add(delta)` changes a task counter; `Done()` is exactly `Add(-1)`; `Wait()` blocks until the counter is zero.
- `Wait` on a zero counter returns immediately.
- Memory model: `Done` (or the return of the function passed to `Go`) "synchronizes before" the return of the `Wait` it unblocks, so after `Wait` you can read what the goroutines wrote without extra locking.
- Go 1.25 `wg.Go(f)` is `Add(1)` + `go` + deferred `Done`. The docs now say callers should prefer `Go`. A goroutine started by `Go` may itself call `Go`, because the counter is already above zero.

### 2. Why `Add` must come first

From the `Add` docs: positive deltas that start from a zero counter **must happen before** `Wait`. If the goroutine calls `Add` itself, the scheduler may run `Wait` first; it sees 0 and returns while the work has not even started.
Section 2 forces that schedule with a gate channel to make it deterministic. Recent `go vet` (checked with go1.26.3) has a `waitgroup` analyzer that reports `WaitGroup.Add called from inside new goroutine` for the simple case where `Add` is the first statement of the `go func`.

### 3. Rules that panic or break

- Counter below zero: `panic("sync: negative WaitGroup counter")` (an extra `Done`, or `Add(-2)` on a counter of 1).
- Reusing is fine, but new `Add`/`Go` calls must happen after all previous `Wait` calls have returned; otherwise you can get `sync: WaitGroup is reused before previous Wait has returned` or `sync: WaitGroup misuse: Add called concurrently with Wait`.
- "A WaitGroup must not be copied after first use." It contains a `noCopy` field, so `go vet` (copylocks) reports `passes lock by value: sync.WaitGroup contains sync.noCopy`. Pass `*sync.WaitGroup`, or keep it in a struct you always use by pointer.

### 4. How it works (from `$(go env GOROOT)/src/sync/waitgroup.go`, go1.26.3)

```go
type WaitGroup struct {
	noCopy noCopy
	// Bits (high to low):
	//   bits[0:32]  counter
	//   bits[32]    flag: synctest bubble membership
	//   bits[33:64] wait count
	state atomic.Uint64
	sema  uint32
}
```

- The **counter** lives in the high 32 bits and the **number of waiters** in the low 31 bits; one bit in between marks `testing/synctest` bubbles. One 64-bit atomic holds both, so they change together.
- `Add` does `state.Add(uint64(delta) << 32)`. If the counter is negative it panics. If the counter reached 0 and there are waiters, it stores 0 and calls `runtime_Semrelease(&wg.sema, ...)` once per waiter.
- `Wait` loads the state; if the counter is 0 it returns. Otherwise it increments the waiter count with a `CompareAndSwap` loop and sleeps on `sema`. After waking up it checks that the state is 0 again, which is how reuse-before-return is detected.
- `Go` calls `Add(1)` and starts a goroutine whose deferred function calls `Done`, **unless `f` panicked**: then it re-panics without `Done`, on purpose, so `Wait` cannot return and let `main` exit before the crash completes.

### 5. Collecting results

| Pattern | When |
| --- | --- |
| one slot per goroutine (`out[i] = ...`) | the number of tasks is known; no lock, order preserved |
| mutex around a shared map/slice | keys are not known upfront |
| channel + `go func() { wg.Wait(); close(ch) }()` | stream results to a consumer with `for range ch` |

Distinct slice elements are distinct variables, so writing `out[i]` from different goroutines is not a race. Appending to one shared slice is.

### 6. Bounding concurrency, errors and panics

- A buffered channel of size `n` is a simple semaphore: send to acquire, receive to release. The WaitGroup still waits for all tasks.
- A WaitGroup has no error value and no cancellation: it always waits for every task. Store errors per slot and `errors.Join` them, or use `errgroup` (its own topic) when you need the first error and a cancelled context.
- `f` passed to `Go` "must not panic". A panic in any goroutine kills the whole process, and `Go` does not recover it for you. Section 9 runs a child process to show this; recover inside `f` if a task may panic.

## Example

`main.go` (run with `go run .`). The output is deterministic: goroutines write to fixed slots, map keys and channel results are sorted, and the semaphore section prints only aggregates. Section 9 re-runs the program itself as a child process and prints only the first line of its stderr.

Expected output:

```text
== 1. Add/Done/Wait vs wg.Go ==
classic Add/Done: [1 4 9 16 25]
wg.Go:            [1 4 9 16 25]
nested wg.Go visited nodes: 15
Wait on an empty WaitGroup returns immediately

== 2. Add inside the goroutine is a bug ==
wrong: Wait returned, worker ran = false
right: Wait returned, worker ran = true

== 3. negative counter panics ==
extra Done: sync: negative WaitGroup counter
Add(-2) after Add(1): sync: negative WaitGroup counter
balanced Add(3)/Add(-3): no panic

== 4. *sync.WaitGroup ==
workers: [w0 w1 w2]
tracker jobs: 4

== 5. reuse after Wait ==
round 1 done, running total 10
round 2 done, running total 30
round 3 done, running total 60

== 6. collecting results ==
index slots: [2 4 5 4 4]
mutex map:   done=DONE go=GO group=GROUP sync=SYNC wait=WAIT
channel:     [done! go! group! sync! wait!]

== 7. semaphore-bounded concurrency ==
tasks done: 10, max in flight <= 3: true

== 8. no error propagation ==
joined errors:
item 3: divisible by 3
item 6: divisible by 3

== 9. panic inside wg.Go ==
child stderr: "panic: boom [recovered, repanicked]"
child exit code: 2, printed ""
with recover inside f: recovered: boom
```

The child's message ends in `[recovered, repanicked]` because `WaitGroup.Go` recovers the panic and panics again with the same value; recent runtimes print that suffix instead of printing the value twice.

## Common pitfalls

1. **Calling `Add` inside the goroutine.** `Wait` may run first, see 0 and return early; you then read half-filled results or exit while work is still running.
   Call `Add` before the `go` statement, or use `wg.Go`.
2. **Passing a WaitGroup by value.** The callee's `Done` decrements its copy. With `go work(wg)` after `wg.Add(1)` the original counter stays at 1 and the program ends with `fatal error: all goroutines are asleep - deadlock!`.
   Pass `&wg` and let `go vet` catch the rest.
3. **Assuming `wg.Go` makes panics safe.** It does not recover; the process crashes (section 9). Also, `wg.Go` does not limit concurrency: 10 000 calls start 10 000 goroutines unless you add a semaphore.

## Exercise

Write `func FetchAll(urls []string, limit int, fetch func(string) (int, error)) ([]int, error)`:

- Run at most `limit` fetches at the same time, using `wg.Go` and a semaphore channel.
- Return sizes in the same order as `urls`, without a mutex.
- Return all errors joined with `errors.Join`, each prefixed with its URL; a panic in `fetch` must become an error for that URL instead of crashing the program.
- Write a test with a fake `fetch` that records the maximum number of concurrent calls and checks it never exceeds `limit`, and run it with `go test -race`.
- Then compare your code with an `errgroup` version using `SetLimit` (see the `errgroup` topic) and note what each one does after the first error.

## References

- sync.WaitGroup: https://pkg.go.dev/sync#WaitGroup
- WaitGroup.Go: https://pkg.go.dev/sync#WaitGroup.Go
- Go 1.25 release notes: https://go.dev/doc/go1.25
- The Go Memory Model: https://go.dev/ref/mem
- go vet copylocks analyzer: https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/copylock
- go vet waitgroup analyzer: https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/waitgroup
- Source: https://go.dev/src/sync/waitgroup.go
