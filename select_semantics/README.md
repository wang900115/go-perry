# select_semantics

How Go's `select` statement really behaves, one numbered section per rule.

## What the code does

1. **Blocking and timeout**: `select` waits until one case can proceed; `time.After` adds a timeout.
2. **Random choice**: with two ready cases, 10,000 rounds pick each about half the time. Source order is not a priority.
3. **`default`**: makes `select` non-blocking (try-send into a full queue, try-receive from an empty one).
4. **Eager evaluation**: every channel operand and every send value is evaluated once, in source order, before a case is chosen, even for the case that loses.
5. **nil channels**: a nil channel is never ready, so setting a closed input to `nil` disables its case. Used to merge two streams until both close.
6. **Closed channels are always ready**: an unhandled closed channel turns the loop into a busy loop.
7. **Priority**: a nested non-blocking `select` drains the high-priority channel first.
8. **`break`**: a plain `break` only leaves the `select`; a labeled `break` leaves the loop.

## Run

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full explanation, the expected output, pitfalls and an exercise.
