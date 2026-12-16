# sync_waitgroup

Waiting for a group of goroutines with `sync.WaitGroup`.

- `Add(n)` before starting work, `Done()` (= `Add(-1)`) when a task ends, `Wait()` blocks until the counter is zero.
- Go 1.25 `wg.Go(f)` does `Add(1)` + `go` + deferred `Done` for you; a `wg.Go` task may itself call `Go`.
- `Add` must happen **before** the `go` statement and before `Wait`; otherwise `Wait` can see 0 and return early (`go vet` has a `waitgroup` check).
- A counter below zero panics with `sync: negative WaitGroup counter`.
- Never copy a WaitGroup after use: pass `*sync.WaitGroup` (`go vet` copylocks).
- A WaitGroup can be reused once `Wait` has returned.
- Collect results race-free: one slice slot per goroutine, a mutex, or a channel closed after `Wait`.
- Bound concurrency with a buffered semaphore channel.
- No errors, no cancellation (see `errgroup`); a panic in a `wg.Go` task still crashes the process.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
