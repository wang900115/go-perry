# Constants and iota: Untyped Constants, Default Types, and Enum Patterns

> Go version used: `go1.26.3`. Everything here works on any Go 1.x release (`%T` output and error wording are from go1.26.3).

## Why learn this

You already met constants in almost every topic in this repo: `time.Second`, `math.MaxInt64`, `os.O_RDONLY`, `http.StatusOK`, `slog.LevelInfo`.
Understanding how they work explains questions like:

- Why does `5 * time.Second` compile, but `n * time.Second` (with `n int`) does not?
- Why does `fmt.Println(math.MaxUint64)` fail to compile, while `uint64(math.MaxUint64)` works?
- How do I write an enum in Go, and give it a readable `String()`?
- How do packages like `os` define flags that you combine with `|`?

Spec: https://go.dev/ref/spec#Constants, https://go.dev/ref/spec#Iota, https://go.dev/ref/spec#Constant_expressions
Blog post: https://go.dev/blog/constants

## Core concepts

### 1. Untyped vs typed constants

```go
const a = 5        // untyped integer constant
const b int = 5    // typed constant of type int
```

An **untyped** constant is just a value of a *kind* (integer, rune, float, complex, string, bool). It gets a type only when it is used
in a place that needs one: assigned to a variable, passed to a function, or combined with a typed operand.

- `a * time.Second` compiles: the untyped `5` is converted to `time.Duration`.
- `b * time.Second` does not: `mismatched types int and time.Duration`. You need `time.Duration(b) * time.Second`.

That is why the standard library declares many constants untyped (`math.Pi`, `math.MaxInt64`), so they work with any numeric type.

### 2. Default types

When the context has no type (`x := 1`, or an `interface{}`/`any` parameter such as `fmt.Println`'s), the constant gets its **default type**:

| Kind | Example | Default type |
| --- | --- | --- |
| integer | `1` | `int` |
| rune | `'x'` | `rune` (`int32`) |
| float | `1.0` | `float64` |
| complex | `1i` | `complex128` |
| string | `"hi"` | `string` |
| boolean | `1 > 0` | `bool` |

So `fmt.Println(math.MaxUint64)` tries to make an `int` out of 18446744073709551615 and fails with `(overflows)`. `uint64(math.MaxUint64)` picks the type explicitly.

### 3. Exact arithmetic at compile time

Untyped numeric constants are computed by the compiler with arbitrary precision. The spec requires at least 256 bits for integer
constants and a 256-bit mantissa for float constants; implementations may use more (https://go.dev/ref/spec#Constants).
The value only has to **fit when it becomes typed**:

- `const YB = 1 << 80` is legal. `YB / ZB` is `1024`. Only `fmt.Println(YB)` fails, because then it must become an `int`.
- `const big = 1e300; big*big/big` is exactly `1e300`. The same expression with a `float64` variable gives `+Inf`, because `v*v` overflows first.
- `0.1 + 0.2` as a constant expression prints `0.3`: it is computed exactly and rounded once. With a variable it is `0.30000000000000004`.

Inside the compiler, `go/constant` (https://pkg.go.dev/go/constant) represents these values with `math/big` integers, rationals and floats.
The generated machine code only ever sees the final, already-typed value; there is no run-time cost.

### 4. `iota`

`iota` is a predeclared identifier that is valid only inside a `const` declaration:

- It is **0 at the first line of each `const (...)` block** and increases by 1 for **each line** (each ConstSpec), whether or not the line uses it.
- A line with no expression **repeats the previous line's type and expression** (implicit repetition), with the new `iota`.
- Two names on one line (`A, B = iota, iota*10`) share the same `iota`.

```go
type Weekday int

const (
    Sunday Weekday = iota // 0
    Monday                // 1  (= Weekday(iota) again)
    Tuesday               // 2
)
```

### 5. Common patterns

- **Enum with a named type** so you cannot accidentally pass a plain int, plus a `String()` method so `fmt` prints the name
  (`Stringer`, see `fmt_formatting`). For many values, `golang.org/x/tools/cmd/stringer` can generate `String()` for you.
- **Zero value means "unknown"**: put `StateUnknown State = iota` first, so an uninitialized field is not silently a valid state.
- **`_` to skip** a value (reserved or deprecated).
- **Bit flags**: `Read Perm = 1 << iota` gives 1, 2, 4. Combine with `|`, test with `&`, clear with `&^` (AND NOT).
- **Expressions**: `KB = 1 << (10 * iota)` after a `_ = iota` line gives 1024, 1048576, ...

### 6. Shifts with a non-constant count

The rule (https://go.dev/ref/spec#Operators, shift section): if the left operand of a **non-constant** shift is an untyped constant,
it first gets the type it would have if the shift expression were replaced by the left operand alone.

- `var g float64 = 1 << n` is a compile error: `1` would become `float64`, and you cannot shift a float.
- `float64(1 << n)` is the same error: a conversion is also such a context.
- Fix: give the operand a type yourself: `float64(int(1) << n)`.
- `1 << n` with `n = 63` in an `int` context wraps to `-9223372036854775808` at run time (on 64-bit platforms), while `1 << 63` as a constant passed to `fmt.Println` does not compile.

## Complete example

`main.go` in this directory. Run it:

```bash
go run .
```

Expected output (go1.26.3, 64-bit `int`, e.g. Windows/Linux amd64):

```text
== 1. iota enums with String ==
Sunday Monday Tuesday Weekday(7)
Tuesday 2

== 2. skip with _ and zero value ==
zero value: 0 == StateUnknown: true StateRunning: 3

== 3. bit flags ==
r-- -w- --x r-x 5
after |= Write, &^= Exec: rw-

== 4. untyped constants are exact (arbitrary precision) ==
KB MB GB: 1024 1048576 1073741824
YB / ZB = 1024
huge >> 98 = 4
big*big/big constant: 1e+300
v*v/v float64 run time: +Inf
0.1+0.2 constant: 0.3 | run time: 0.30000000000000004

== 5. default types of untyped constants ==
int float64 int32 complex128 string bool
interface holds int

== 6. untyped mixes freely, typed does not ==
5s
5s
5 255 9223372036854775807 18446744073709551615

== 7. iota counts lines ==
A B C D E F: 0 0 1 10 2 20
X Y Z: x 1 2

== 8. pitfall: constant vs variable shift ==
1<<62 constant: 4611686018427387904
1<<n with n=63 at run time wraps (int): -9223372036854775808
float64(1<<n): -9.223372036854776e+18
integer division of constants: 3/2 = 1 | 3.0/2 = 1.5
```

The commented-out lines in `main.go` show the exact compiler errors; uncomment one at a time to see them.

## Common pitfalls

1. **Overflow appears where the constant is used, not where it is declared.** `const YB = 1 << 80` compiles; `fmt.Println(YB)` or `var x int = YB` does not.
   The same happens with `fmt.Println(math.MaxUint64)`. Convert explicitly when the default type is wrong.
2. **A typed constant loses flexibility.** `const timeout int = 5` cannot be multiplied by `time.Second`. Leave constants untyped unless you want the
   type checking (as with enums), and for durations write `const timeout = 5 * time.Second` so the constant is already a `time.Duration`.
3. **Reordering or inserting `iota` lines changes values.** If the numbers are stored in a database, sent over the network, or written to a file,
   adding a new constant in the middle silently changes the meaning of old data. Append only, or assign explicit values for persisted enums.
   Also remember `iota` counts lines, so an unrelated constant at the top of the block shifts everything (`X = "x"` makes `Y` start at 1).

## Exercise

Create a `LogLevel` type with the constants `Debug`, `Info`, `Warn`, `Error` such that:

1. The zero value of `LogLevel` is **not** a valid level (it should print as `LogLevel(0)`).
2. `String()` returns `"DEBUG"`, `"INFO"`, `"WARN"`, `"ERROR"`.
3. Add a `ParseLogLevel(s string) (LogLevel, error)` that accepts those names case-insensitively and returns an error for anything else.
4. Separately, define a `Feature` bit-flag type with at least four flags, write `func (f Feature) Has(x Feature) bool`, and a `String()`
   that prints set flags joined by `|` (for example `"Beta|Metrics"`, and `"0"` when none are set).
5. Bonus: declare `const MaxRetries = 3` and `const Backoff = 200 * time.Millisecond`, then compute `MaxRetries * Backoff` and explain why it compiles.
   Then change `MaxRetries` to `const MaxRetries int = 3` and explain the compiler error.

## Suggested directory

`const_iota`
