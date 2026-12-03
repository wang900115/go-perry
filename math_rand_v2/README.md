# math_rand_v2

Pseudo-random numbers with `math/rand/v2` (Go 1.22+).

- Top-level functions (`IntN`, `Float64`, `N`, `Shuffle`, ...) are seeded by the runtime and safe for concurrent use. There is no `Seed` in v2.
- For reproducible sequences, build a local generator: `rand.New(rand.NewPCG(s1, s2))` or `rand.New(rand.NewChaCha8(seed))`.
- A `*rand.Rand` (and its `Source`) is **not** safe for concurrent use: one per goroutine, or a lock.
- `rand.N` is generic over integer types, so `rand.N(500*time.Millisecond)` gives a random `time.Duration` (handy for backoff jitter).
- `IntN`/`N` are unbiased; `x % n` is biased unless `n` divides the range evenly.
- `IntN(n)` panics when `n <= 0`.
- Names changed from v1: `Intn` -> `IntN`, `Int63` -> `Int64`, `Int63n` -> `Int64N`.
- Never use `math/rand` for tokens, passwords or keys: use `crypto/rand` (`crypto/rand.Text`, Go 1.24+).

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
