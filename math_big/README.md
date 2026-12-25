# math_big

Arbitrary-precision arithmetic with `math/big`: `big.Int`, `big.Rat` and `big.Float`.

- Fixed-size integers wrap silently (`MaxInt64+1` is negative, `uint64` 25! is wrong); `big.Int` grows as needed.
- `z.Op(x, y)` stores the result in the **receiver** `z` and returns `z`, so calls chain and results can reuse memory (`acc.Mul(x, x)` allocates 0 times once `acc` is big enough).
- Using an operand as the receiver (`c.Add(c, b)`) overwrites it; aliasing is allowed but intentional.
- A `big.Int` is `{neg bool; abs []Word}`: `b := *a` is a **shallow copy** that shares the words. Copy with `new(big.Int).Set(a)`.
- Compare with `Cmp`/`Sign`; `==` on `*big.Int` compares pointers. Use `String()` as a map key.
- `Quo`/`Rem` truncate like Go's `/` and `%`; `Div`/`Mod` are Euclidean (`-7 mod 2 == 1`). Division by zero panics.
- `SetString` returns `(nil, false)` on failure; base prefixes and `_` are only accepted with base 0.
- `big.Rat` is exact (`0.1+0.2 == 3/10`) and normalized; `FloatString(n)` rounds halves away from zero. Good for money.
- `big.Float` precision is in **bits**: `NewFloat(0.1)` is already the rounded 53-bit value; parse decimal strings at the precision you need; the zero value adopts the larger operand precision; `Acc()` reports rounding direction.
- `Exp(x, y, m)` and `ProbablyPrime` for number theory; `math/big` is **not constant-time**, so do not build real crypto on it.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
