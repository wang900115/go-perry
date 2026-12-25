# math/big: Arbitrary-Precision Arithmetic

> Go version used: `go1.27.5` (go.mod says `go 1.26.3`, like the sibling topics). Everything used here exists in older releases too: `big.Int`/`big.Rat` since Go 1.0, `big.Float` since Go 1.5, base-0 underscores in `SetString` since Go 1.13, `range 12` over an integer since Go 1.22.

## Why learn this

- **Values bigger than 64 bits**: blockchain amounts (wei is 10^-18 ETH, balances overflow `uint64`), 128/256-bit IDs, factorials and combinatorics.
- **Exact decimal math**: money, ratios, interest calculations where `float64` rounding errors are not acceptable (`big.Rat`).
- **High-precision floating point**: scientific constants, checking float algorithms against a reference (`big.Float`).
- **Number theory**: `Exp(x, y, m)`, `ModInverse`, `GCD`, `ProbablyPrime` (the `schnorr` topic in this repo already uses `math/big`).
- Parsing huge numbers from JSON/strings (`encoding/json`'s `json.Number` -> `big.Int.SetString`).

The earlier `strconv_parsing` topic showed `ErrRange` when a number does not fit; `math/big` is what you reach for when it must fit.

Docs: https://pkg.go.dev/math/big · https://pkg.go.dev/math/big#Int · https://pkg.go.dev/math/big#Rat · https://pkg.go.dev/math/big#Float

## Core concepts

### 1. Three types

| Type | Represents | Typical use |
| --- | --- | --- |
| `big.Int` | signed integer of any size | IDs, crypto math, factorials |
| `big.Rat` | exact fraction `a/b` (always normalized, `b > 0`) | money, ratios |
| `big.Float` | binary floating point with a chosen mantissa precision (bits) | high-precision constants |

The zero value of all three is a usable `0`. Always work with pointers (`*big.Int`).

### 2. The receiver is the destination

```go
z.Add(x, y) // z = x + y, returns z
```

Every arithmetic method writes the result into its receiver and returns it. That gives you:

- **Chaining**: `new(big.Int).Mul(a, b)` creates the result and computes it in one expression.
- **Aliasing is allowed**: `r.Add(r, x)` is fine (like `r += x`).
- **Memory reuse**: an `Int` is `struct{ neg bool; abs nat }`, where `nat` is `[]Word` (a slice of machine words, little-endian). When the receiver's slice has enough capacity, the result is written into it with no allocation. The example measures `testing.AllocsPerRun`: `new(big.Int).Mul(x, x)` = 1 alloc, `acc.Mul(x, x)` on a reused `acc` = 0.

The flip side: `c.Add(c, b)` **overwrites `c`**. If you still need `c`, write the result into a new `Int`.

### 3. Shallow copies are not supported

Because `abs` is a slice, `b := *a` copies the slice header and shares the backing array. The `big.Int` docs say: *"shallow copies of Ints are not supported and may lead to errors"*. In the example, after `a.Add(a, 1)` the shallow copy changes too. Use `new(big.Int).Set(a)`. The same applies to structs that hold `big.Int` by value: copying the struct copies the problem. Store `*big.Int` in structs, and `Set` when you need an independent value.

### 4. Comparing

`p == q` on two `*big.Int` compares pointers. Use `p.Cmp(q)` (-1/0/+1), `p.Sign()`, or `CmpAbs`. A `big.Int` value is not useful as a map key; use `p.String()` (or `p.Bytes()` for non-negative values).

### 5. Division: truncated vs Euclidean

| Method | -7 / 2 | -7 rem/mod 2 | Rule |
| --- | --- | --- | --- |
| Go `/`, `%` | -3 | -1 | truncate toward zero |
| `Quo`, `Rem`, `QuoRem` | -3 | -1 | same as Go |
| `Div`, `Mod`, `DivMod` | -4 | 1 | Euclidean: `0 <= m < |y|` |

Use `Mod` for modular arithmetic (you want a non-negative result). Division by zero panics with `division by zero`.

### 6. Parsing and formatting

`SetString(s, base)` returns `(z, true)` or `(nil, false)`; the whole string must be valid. Only base `0` reads prefixes (`0x`, `0o`, `0b`) and `_` separators. `Text(base)` formats in base 2..62; `fmt` verbs `%d %x %b %o` and `%s` also work, and `big.Int` implements `json.Marshaler`/`TextMarshaler` (JSON numbers, not strings).

### 7. `big.Rat`: exact fractions

- `SetString("0.1")` gives exactly `1/10`; `0.1 + 0.2 == 3/10`.
- `SetFloat64(0.1)` gives the **exact binary value** of the float64 (`3602879701896397/36028797018963968`): the error is already in the float. Build Rats from strings or integers.
- `FloatString(n)` prints `n` decimals, rounding halves **away from zero** (not banker's rounding).
- Numerators and denominators grow with every operation (compound interest for 12 months: a 125-bit denominator). Round at business boundaries, or long loops become slow.

### 8. `big.Float`: precision is in bits

- Precision = mantissa bits. 53 bits ~ 15.9 decimal digits; for `d` decimal digits use about `d * 3.33` bits.
- `big.NewFloat(0.1)` has precision 53 and holds the already-rounded float64 value. To get a precise 0.1, parse the string at the precision you want (`ParseFloat("0.1", 10, 200, big.ToNearestEven)` or `SetPrec(200).SetString("0.1")`).
- A receiver with precision 0 (the zero value) adopts the larger operand precision; a receiver with a precision rounds every result to it.
- `Acc()` tells you whether the last result was `Exact`, `Below` or `Above` the true value. Rounding modes: `ToNearestEven` (default), `ToZero`, `AwayFromZero`, ...
- `Sqrt` exists; there is no `Exp`/`Log`/`Sin` in the standard library.

### 9. Not constant-time

The `big.Int` docs warn that methods may leak values through timing and that `Int` is *"not well-suited to implement cryptographic operations"*. `Exp` and `ProbablyPrime` are fine for learning and for public values; real crypto should use `crypto/*` packages.

## Complete example

`main.go` in this directory. Run it with:

```bash
go run .
```

Expected output (verified with `go1.27.5` on linux/amd64 and GOARCH=386; identical across runs):

```text
== 1. overflow
int64 MaxInt64+1 = -9223372036854775808
uint64 25!       = 7034535277573963776 (wrong, wrapped)
big.Int 25!      = 15511210043330985984000000
bits needed      = 84
MulRange(1, 25)  = 15511210043330985984000000

== 2. receiver is the destination
z.Add(a, b) -> 13 | a, b unchanged: 10 3
(a*b)+7       -> 37
c.Add(c, b)   -> c = 13 | sum == c: true
allocs/op: new(big.Int).Mul = 1, acc.Mul (reused) = 0

== 3. shallow copy vs Set
a       = 1267650600228229401496703205382
shallow = 1267650600228229401496703205382 <- changed too, shares a's words
deep    = 1267650600228229401496703205381 <- independent copy

== 4. comparing
p == q    : false (pointer comparison)
p.Cmp(q)  : 0
Sign(-7)  : -1
seen[q]   : true

== 5. Quo/Rem vs Div/Mod
Go: -7/2 = -3, -7%2 = -1
QuoRem   = -3, -1  (truncated)
DivMod   = -4, 1  (Euclidean, m >= 0)
divide by zero -> panic: division by zero

== 6. SetString
base 10 : 123456789012345678901234567890 true
base 0  : 65535 true
base 16 : <nil> false (prefix and _ only valid with base 0)
bad     : <nil> false
Text(2) : 1010 | Text(36): zz

== 7. big.Rat (exact fractions)
const   0.1+0.2       = 0.3 (untyped constants are exact at compile time)
float64 x+y           = 0.30000000000000004
Rat     0.1+0.2       = 3/10 = 0.30
NewRat(6, 4)          = 3/2 (normalized)
SetFloat64(0.1)       = 3602879701896397/36028797018963968
compound, exact denom = 125 bits
compound, to cents    = 1035.57
FloatString(0) of 5/2 = 3 (half away from zero)

== 8. big.Float precision
NewFloat(0.1) prec  = 53
NewFloat(0.1) 30dp  = 0.100000000000000005551115123126
Parse 0.1 @200 bits = 0.100000000000000000000000000000
zero value adopts   = 200 bits
1/3 @20 bits        = 0.3333334923 Above
sqrt(2) @200 bits   = 1.41421356237309504880168872420969807856967187537695

== 9. Exp and ProbablyPrime
2^127-1 prime?   = true
3^(p-1) mod p    = 1
2^1000 digits    = 302
```

Things to notice:

- Section 7: `0.1+0.2` written as constants prints `0.3` because untyped constant arithmetic is exact at compile time. Only variables show the float64 error.
- Section 3: the shallow copy is not caught by `go vet` (no copylocks-style check for `big.Int`).
- Section 2: the allocation counts are from this machine; they depend on the implementation and may differ across Go versions.

## Common pitfalls

1. **Overwriting an operand by using it as the receiver.** `total := price.Mul(price, qty)` changes `price`. Write `total := new(big.Int).Mul(price, qty)` unless you mean to update in place.
2. **Shallow copying.** `b := *a`, copying a struct that contains `big.Int` by value, or `append`ing `big.Int` values all share the underlying words. Use `*big.Int` and `Set`.
3. **Building `Rat`/`Float` from a float64.** `new(big.Rat).SetFloat64(0.1)` and `big.NewFloat(0.1)` keep the float64's binary error. Start from strings (`SetString`) or integers (`NewRat(1, 10)`).

## Exercise (no answer given)

Write a `money` program that splits a bill exactly:

1. Read amounts as strings like `"1234.56"` and parse them into `*big.Rat` (reject invalid input using the `ok` result).
2. Add a 10% service charge and 5% tax (tax on the subtotal plus service charge).
3. Split the total among `n` people so that every share is a whole number of cents **and the shares sum exactly to the rounded total** (the remaining cents go to the first people).
4. Print each share with `FloatString(2)` and prove the sum is exact with `Cmp`.

Bonus: compute the same split with `float64` and print the first input where the float version is off by one cent.

## Suggested directory

`math_big/`
