# strconv: Parsing and Formatting Numbers, Bools, and Quoted Strings

> Go version used: `go1.26.3`. Everything here works on Go 1.13+ (base-0 prefixes `0b`/`0o` and `_` separators in `ParseInt`, and hex floats in `ParseFloat`, were added in Go 1.13).

## Why learn this

Every program that reads text input turns strings into numbers somewhere:

- Query parameters and path values in HTTP handlers (`r.PathValue("id")` returns a string)
- Environment variables, config files, CSV columns, command-line arguments (`flag_cli` uses it internally)
- Building log lines, keys and protocol messages fast without `fmt` (`AppendInt`, `Itoa`)
- Printing floats that read back exactly (`FormatFloat(f, 'g', -1, 64)`)
- Producing or reading Go-style quoted strings (`Quote`, `Unquote`)

`fmt.Sscan` and `fmt.Sprint` can do some of this, but `strconv` is stricter, faster, and gives typed errors.

Docs: https://pkg.go.dev/strconv

## Core concepts

### 1. `ParseInt(s, base, bitSize)` and `Atoi`

```go
func ParseInt(s string, base int, bitSize int) (i int64, err error)
func Atoi(s string) (int, error) // same as ParseInt(s, 10, 0), converted to int
```

- **The whole string must be a number.** No leading or trailing spaces (`" 42"` fails); use `strings.TrimSpace` first if you need to. A leading `+` or `-` is allowed.
- **`base`** 2 to 36, or **0**: with base 0 the prefix decides (`0x` hex, `0o` or a leading `0` octal, `0b` binary, else decimal), and `_` separators are allowed as in Go literals.
  With an explicit base, `"0x1F"` and `"1_000"` are syntax errors. `Atoi("08")` is 8, because `Atoi` uses base 10.
- **`bitSize`** 0, 8, 16, 32 or 64 only sets the **allowed range**. The return type is always `int64` (`uint64` for `ParseUint`), so you convert afterwards, e.g. `int8(v)`. `0` means the size of `int` (`strconv.IntSize`, 64 on amd64/arm64, 32 on 32-bit platforms).

### 2. Errors: `*NumError`, `ErrSyntax`, `ErrRange`

Every parse function returns a `*strconv.NumError{Func, Num, Err}` (https://pkg.go.dev/strconv#NumError). It has an `Unwrap` method (Go 1.14+), so:

```go
errors.Is(err, strconv.ErrSyntax) // not a number at all
errors.Is(err, strconv.ErrRange)  // a number, but it does not fit bitSize
var ne *strconv.NumError; errors.As(err, &ne) // ne.Func, ne.Num (the input)
```

Important: on `ErrRange` the returned value is **not zero**. It is clamped to the nearest limit (`ParseInt("200", 10, 8)` returns `127`).
On `ErrSyntax` it is `0`. Code that ignores `err` silently stores 127 or 255. (This ties back to `error_wrapping`.)

### 3. `ParseFloat`

- Accepts decimal (`3.14`, `.5`, `1e3`), hex floats (`0x1p-2`), `_` separators, and case-insensitive `inf`/`infinity`/`nan`.
- Rounds to the **nearest** representable value (IEEE 754 round half to even). It returns `float64` even with `bitSize` 32, but the value is then exactly representable as `float32`.
- Overflow (`1e400`) returns `±Inf` **and** `ErrRange`. Underflow (`1e-400`) returns `0` with **no error** (observed in the example; the docs only describe the overflow case).

### 4. `FormatFloat(f, fmt, prec, bitSize)`

- `fmt`: `'f'` (no exponent), `'e'` (exponent), `'g'` (`'e'` for large exponents, else `'f'`), plus `'b'`, `'x'`, `'E'`, `'G'`, `'X'`.
- `prec` **-1** means "the fewest digits that parse back to exactly the same value". For run-time `a + b` with `a, b := 0.1, 0.2`
  that is `0.30000000000000004`; with `prec` 2 it is `0.30`. `FormatFloat(x, 'g', -1, 64)` is the safe way to serialize a float.
- Careful with constants: `0.1 + 0.2` written as a **constant expression** is computed exactly at compile time (https://go.dev/ref/spec#Constant_expressions)
  and then rounded once, so it prints `0.3`. The example shows both.
- **`bitSize` matters for float32.** `float32(0.1)` widened to `float64` is `0.10000000149011612`; formatting it with `bitSize` 32 finds the shortest string for a float32, which is `0.1`.
- Rounding is to nearest, ties to even on the exact binary value: `2.5` -> `2`, `3.5` -> `4`.

### 5. `ParseBool` and `FormatInt`

`ParseBool` accepts exactly `1, t, T, TRUE, true, True, 0, f, F, FALSE, false, False`. `"yes"`, `"on"` and `"tRuE"` are syntax errors.
`FormatInt(i, base)` uses lowercase letters for bases above 10 (`FormatInt(35, 36)` is `z`).

### 6. Quoting

`Quote` returns a double-quoted Go string literal, escaping control characters and invalid UTF-8 (`\xff`) but keeping printable
Unicode (`世界`). `QuoteToASCII` escapes everything outside ASCII (`\u4e16`). `Unquote` accepts `"..."`, `\`...\`` and single-rune `'x'` literals.
`fmt`'s `%q` verb uses these functions.

### 7. How it works inside, and allocations

`FormatInt`/`Itoa` write digits right to left into a fixed array on the stack, then make one string. For 0 to 99 there is a fast path that
slices a constant string of all two-digit numbers, so `Itoa(42)` does **not allocate**
(see `small` in https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/strconv/itoa.go).
The `Append*` family (`AppendInt`, `AppendFloat`, `AppendQuote`, `AppendBool`) writes into your `[]byte`, so reusing a buffer costs 0 allocations.
The example measures this with `testing.AllocsPerRun`, which can be called from a normal program. The numbers depend on the Go version and the escape analysis of the call site, so treat them as "measured on go1.26.3", not as a guarantee.

## Complete example

`main.go` in this directory. Run it with:

```bash
go run .
```

Expected output (verified with go1.26.3; also cross-compiled with `GOOS=windows`):

```text

== 1. Atoi and ParseInt(s, base, bitSize) ==
Atoi("08")                     -> 8
Atoi(" 42")                    -> 0  (ErrSyntax: strconv.Atoi: parsing " 42": invalid syntax)
Atoi("+42")                    -> 42
ParseInt("ff", 16, 64)         -> 255
ParseInt("0x1F", 0, 64)        -> 31
ParseInt("0x1F", 16, 64)       -> 0  (ErrSyntax: strconv.ParseInt: parsing "0x1F": invalid syntax)
ParseInt("0o17", 0, 64)        -> 15
ParseInt("017", 0, 64)         -> 15
ParseInt("1_000_000", 0, 64)   -> 1000000
ParseInt("1_000_000", 10, 64)  -> 0  (ErrSyntax: strconv.ParseInt: parsing "1_000_000": invalid syntax)

== 2. bitSize: out of range returns the CLAMPED value + ErrRange ==
ParseInt("200", 10, 8)         -> 127  (ErrRange: strconv.ParseInt: parsing "200": value out of range)
ParseInt("-200", 10, 8)        -> -128  (ErrRange: strconv.ParseInt: parsing "-200": value out of range)
ParseUint("-1", 10, 64)        -> 0  (ErrSyntax: strconv.ParseUint: parsing "-1": invalid syntax)
ParseUint("300", 10, 8)        -> 255  (ErrRange: strconv.ParseUint: parsing "300": value out of range)
int8 after a checked parse: 120 (int8)
strconv.IntSize = 64 (Atoi == ParseInt(s, 10, 0))

== 3. *strconv.NumError ==
Func=ParseInt Num="12a" Err=invalid syntax
full message: strconv.ParseInt: parsing "12a": invalid syntax

== 4. ParseFloat ==
ParseFloat("3.14", 64)         -> 3.14
ParseFloat("1e3", 64)          -> 1000
ParseFloat(".5", 64)           -> 0.5
ParseFloat("inf", 64)          -> +Inf
ParseFloat("-Inf", 64)         -> -Inf
ParseFloat("NaN", 64)          -> NaN
ParseFloat("0x1p-2", 64)       -> 0.25
ParseFloat("1_000.5", 64)      -> 1000.5
ParseFloat("1e400", 64)        -> +Inf  (ErrRange: strconv.ParseFloat: parsing "1e400": value out of range)
ParseFloat("1e-400", 64)       -> 0
ParseFloat("3.14abc", 64)      -> 0  (ErrSyntax: strconv.ParseFloat: parsing "3.14abc": invalid syntax)
ParseFloat("0.1", 32) is float64 0.10000000149011612, exact as float32 0.1

== 5. FormatFloat: format, precision, bitSize ==
0.3 (constant 0.1 + 0.2)
0.30000000000000004
0.30
3.000e-01
1.234567e+06
1e+21 1000000000000000000000
2 4 (round half to even)
0.10000000149011612 vs 0.1
round-trip exact: true
+Inf NaN

== 6. FormatInt / ParseBool ==
-ff 11111111 z 18446744073709551615
ParseBool("1")                 -> true
ParseBool("t")                 -> true
ParseBool("TRUE")              -> true
ParseBool("True")              -> true
ParseBool("tRuE")              -> false  (ErrSyntax: strconv.ParseBool: parsing "tRuE": invalid syntax)
ParseBool("yes")               -> false  (ErrSyntax: strconv.ParseBool: parsing "yes": invalid syntax)
ParseBool("0")                 -> false
ParseBool("F")                 -> false

== 7. Quote / Unquote ==
"tab\there \"quoted\" 世界\x00"
"\u4e16\u754c"
'☺' "\xff"
Unquote("a\tb")                -> "a\tb"
Unquote(`raw\n`)               -> "raw\\n"
Unquote('x')                   -> "x"
Unquote('xy')                  -> ""  (ErrSyntax: invalid syntax)
Unquote(abc)                   -> ""  (ErrSyntax: invalid syntax)
Unquote("unterminated)         -> ""  (ErrSyntax: invalid syntax)

== 8. Allocations: Append*, Itoa, fmt.Sprint ==
AppendInt(buf[:0], 12345) 0 allocs/op
Itoa(42)                 0 allocs/op
Itoa(12345)              1 allocs/op
fmt.Sprint(12345)        1 allocs/op
name="perry" ok=true
```

## Common pitfalls

1. **Using the value when `err` is `ErrRange`.** `ParseInt("300", 10, 8)` returns `127` with an error, and `ParseUint("300", 10, 8)` returns `255`.
   If you log the error and continue, you store a wrong but plausible value. Return or reject on any error.
2. **Parsing with bitSize 64 and then narrowing.** `int32(v)` after `ParseInt(s, 10, 64)` silently wraps (`3000000000` becomes `-1294967296`).
   Pass the target size as `bitSize` so strconv does the range check.
3. **Expecting lenient input.** `" 42"`, `"42\n"` (a line read with `bufio.Reader.ReadString`), `"1,000"`, `"0x1F"` with base 16, and `"yes"` for bools are all syntax errors.
   Trim and normalize the input first, and decide explicitly whether you want base 0 (Go literal rules) or a fixed base.

## Exercise

Write `func ParseSize(s string) (int64, error)` for human-readable sizes such as `"512"`, `"64KiB"`, `"1.5MiB"`, `"2GB"`, `" 10 kb "`:

- Units: none (bytes), `KB/MB/GB` (powers of 1000) and `KiB/MiB/GiB` (powers of 1024), case-insensitive, optional spaces.
- Decimal values are allowed (`1.5MiB`), but the result must be a whole number of bytes, otherwise return an error.
- Return a `*strconv.NumError`-compatible error, so that `errors.Is(err, strconv.ErrSyntax)` and `errors.Is(err, strconv.ErrRange)` work for callers
  (for example, `"9999999GiB"` must be `ErrRange`, not a wrapped-around number).
- Also write `FormatSize(n int64) string` that picks the largest binary unit with at most one decimal (`1536` -> `"1.5KiB"`),
  and check that `ParseSize(FormatSize(n))` gives back `n` for numbers where that is possible.

## References

- strconv package: https://pkg.go.dev/strconv
- NumError: https://pkg.go.dev/strconv#NumError
- ParseInt: https://pkg.go.dev/strconv#ParseInt
- ParseFloat: https://pkg.go.dev/strconv#ParseFloat
- FormatFloat: https://pkg.go.dev/strconv#FormatFloat
- Integer literals (spec): https://go.dev/ref/spec#Integer_literals
- testing.AllocsPerRun: https://pkg.go.dev/testing#AllocsPerRun
