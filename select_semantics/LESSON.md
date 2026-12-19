# select: how Go chooses between channel operations

## Why learn this

`select` is the control structure behind almost every concurrent Go program: timeouts, cancellation with `ctx.Done()`, non-blocking queues, fan-in/merge, worker shutdown, heartbeats. The previous topics (`channel`, `context`, `time_timer`, `sync_waitgroup`) all used `select` in passing. This topic looks at its exact rules, because most `select` bugs come from assuming it behaves like a `switch`.

## Core concepts

Spec: https://go.dev/ref/spec#Select_statements

### Execution in five steps

From the spec:

1. On entry, **every** channel operand of the receive operations and **every** channel and value expression of the send statements is evaluated exactly once, in source order. Receive *targets* on the left (`v := <-ch`, `x[i] = <-ch`) are only evaluated if that case is chosen.
2. If one or more cases can proceed, **one is chosen by uniform pseudo-random selection**. Otherwise, if there is a `default`, it runs. Otherwise the goroutine blocks until some case can proceed.
3. The chosen communication happens (unless it was `default`).
4. For a receive with `:=` or `=`, the targets are assigned.
5. The chosen case's statements run.

### Runtime mechanism (simplified)

The compiler lowers a `select` with more than one channel case into a call to `runtime.selectgo` (`src/runtime/select.go`). A single case plus `default` becomes a direct non-blocking `chansend`/`chanrecv` call, and a single case with no `default` becomes a plain channel operation. `selectgo`:

- builds a random **poll order** (a shuffle of the cases), which is where the fairness comes from;
- builds a **lock order** (cases sorted by channel address) and locks all involved channels in that order, so two goroutines selecting on the same channels cannot deadlock each other;
- pass 1: walks the poll order and takes the first case that is ready right now;
- if none and there is no `default`: enqueues a `sudog` for this goroutine on **every** channel's wait queue and parks;
- when woken by one channel, it dequeues itself from all the others.

So a blocked `select` over N channels costs O(N) to set up and tear down, which is why huge `select` statements are a design smell (use `reflect.Select` only when the number of cases is truly dynamic). These internals are not part of the spec and may change between versions; the description above matches Go 1.26 as far as I know.

### Facts that follow from the rules

- **Order in source is not priority.** Need priority? Use a nested non-blocking `select` (section 7).
- **`default` = non-blocking.** A `select` with only `default` never blocks.
- **A nil channel is never ready** (send or receive). Setting a channel variable to `nil` disables its case. `select {}` (no cases) blocks forever.
- **A closed channel is always ready to receive** (zero value, `ok == false`). A send on a closed channel panics, even inside `select`.
- **`break` inside a case breaks the `select`**, not the surrounding `for`. Use a label or `return`.
- **`time.After` in a loop** creates a new timer every iteration. Since Go 1.23 unreferenced timers can be garbage collected even before they fire (see the `time_timer` topic and https://go.dev/doc/go1.23#timer-changes), so this is no longer a leak, but it is still a new allocation and the timeout restarts every iteration. For a timeout that covers the whole loop, create the timer once outside it.

## Run

```bash
go run .
```

Expected output (verified with Go 1.26.3). The counts in section 2 change every run, and the two `closed -> set to nil` lines in section 5 can appear in either order; everything else is stable:

```
== 1. Blocking and timeout ==
  received: done
  timeout after 20ms (slow never sent)
== 2. Random choice among ready cases ==
  a chosen 5004 times, b chosen 4996 times (out of 10000)
  both chosen roughly half the time: true
== 3. Non-blocking send/receive with default ==
  enqueued 1
  enqueued 2
  queue full, dropped 3
  dequeued 1
  dequeued 2
  queue empty
== 4. All case expressions are evaluated first ==
  evaluating channel for receive
  evaluating channel for send
  computing value to send (expensive!)
  chose receive, got 7
== 5. nil channel disables a case (merge) ==
  evens closed -> set to nil
  odds closed -> set to nil
  received 5 values, sum = 15
== 6. Closed channel is always ready ==
  closed-channel case fired more than 1000 times: true
  ticker still got a fair share: true
== 7. Priority with nested select ==
  order: [high-1 high-2 high-3 low-1 low-2 low-3]
== 8. break leaves the select, not the loop ==
  plain break: loop ran 5 times
  labeled break: loop ran 4 times
```

## Common pitfalls

1. **Expensive or side-effecting expressions in a send case.** `case out <- compute():` calls `compute()` every time the `select` is entered, even when another case wins (section 4). Compute the value before the `select`, or only when you are sure you will send.
2. **Forgetting that closed channels are always ready.** A `for { select { case v := <-in: ... } }` loop without an `ok` check spins at 100% CPU once `in` is closed, processing zero values (section 6). Check `ok` and either `return` or set the channel to `nil`.
3. **`break` that does not break.** Inside a `select` (and a `switch`), `break` only exits that statement, so the loop keeps running (section 8). Use a labeled `break`, or move the loop into a function and `return`.

## Exercise

Write `func firstOf(ctx context.Context, results ...<-chan int) (int, error)` that:

- returns the first value received from any of the channels;
- skips channels that are closed without sending (if all of them close, return an error);
- returns `ctx.Err()` if the context is cancelled first;
- works for any number of channels (hint: either one goroutine per channel forwarding into a single channel, or `reflect.Select`; compare the two).

Then test it with a channel that sends after 30 ms, one that closes immediately, and a context with a 10 ms timeout, and explain the result.

## References

- The Go spec, Select statements: https://go.dev/ref/spec#Select_statements
- Effective Go, Channels: https://go.dev/doc/effective_go#channels
- Go 1.23 timer changes: https://go.dev/doc/go1.23#timer-changes
- `reflect.Select`: https://pkg.go.dev/reflect#Select
- Runtime source: https://github.com/golang/go/blob/master/src/runtime/select.go
