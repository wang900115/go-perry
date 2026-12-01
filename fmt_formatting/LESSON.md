# fmt Formatting: Verbs, Stringer, GoStringer, Formatter, and %!verb Errors

> Go version used: `go1.26.3`. Everything here works on Go 1.20+ (`fmt.FormatString` was added in 1.20; `fmt.Append`/`Appendf`/`Appendln` in 1.19).

## Why learn this

`fmt` is in almost every Go program, but most people only know `%v`, `%d`, and `%s`. The details matter when:

- You write `String()` for domain types (IDs, money, enums) that show up in logs and error messages
- You must keep secrets (tokens, passwords) out of `%v`, `%+v`, and `%#v` output
- You debug with `%+v` / `%#v` and want to know why a value prints the way it does
- A log line shows `%!d(string=...)` or `%!(EXTRA ...)` and you need to read it
- You build `String()` with `Sprintf` and suddenly get a stack overflow

It builds on `interface_values` (method sets, dynamic types) and `error_wrapping` (`%w`).

Docs: https://pkg.go.dev/fmt

## Core concepts

### 1. Verbs and flags

| Directive | Meaning |
| --- | --- |
| `%v` / `%+v` / `%#v` | default / with field names / Go syntax |
| `%T` | Go type of the operand |
| `%d %x %X %o %b` | integers (`%#x` adds `0x`) |
| `%f %e %g` | floats; `%8.3f` = width 8, precision 3 |
| `%s %q` | strings; `%q` quotes and escapes, `%+q` ASCII-only |
| `% x` | hex bytes separated by spaces |
| `-` `0` `+` `#` ` ` | flags: left-align, zero-pad, always sign, alternate form, space |
| `%*d` `%.*f` | width / precision taken from an `int` argument |
| `%[2]s` | explicit argument index (reuse or reorder arguments) |

Maps are printed with keys sorted (since Go 1.12), so `fmt.Println(m)` is stable in tests.

### 2. How fmt decides what to call (the order matters)

For every operand except `%T` and `%p`, fmt (`printArg` -> `handleMethods` in `src/fmt/print.go`) checks, in this order:

1. **`Formatter`** (`Format(f fmt.State, verb rune)`): the type handles every verb and flag itself.
2. **`%#v` + `GoStringer`** (`GoString() string`).
3. For the verbs `%v %s %x %X %q` only:
   - **`error`** (`Error() string`) wins over
   - **`Stringer`** (`String() string`).
4. Otherwise reflection prints the underlying value.

Consequences:

- `%d` on a `Celsius` with `String()` does **not** call `String()`; it prints `%!d(main.Celsius=21.5)` because the underlying kind is float.
- A type with both `Error()` and `String()` prints `Error()`.
- `%#v` ignores `String()`; implement `GoString()` too if `%#v` must hide something.

Source: https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/fmt/print.go

### 3. Method sets decide whether `String()` is found

fmt receives an `interface{}`. A value `User` whose `String` is declared on `*User` does not satisfy `fmt.Stringer`
(the method is not in `User`'s method set), so `fmt.Println(u)` prints `{Perry 30}` while `fmt.Println(&u)` prints `User(Perry)`.
Declare `String` on the value receiver unless the type must not be copied.

### 4. Panics and nil receivers

fmt recovers panics inside `String`/`Error`/`Format`:

- A **nil pointer** receiver that panics prints `<nil>`.
- Any other panic prints `%!v(PANIC=String method: <panic value>)`.

The program keeps running, which also means the bug is easy to miss in logs.

### 5. Errors are printed, not returned

`Printf` never returns a formatting error. Mistakes are written into the output:

| Output | Cause |
| --- | --- |
| `%!d(string=hi)` | wrong type for the verb |
| `%!d(MISSING)` | not enough arguments |
| `%!(EXTRA int=2)` | too many arguments (appended at the very end, after your `\n`) |
| `%!(NOVERB)` | a lone `%` at the end of the format |
| `%!d(<nil>)` | `nil` with a non-`%v` verb |
| `%!w(...)` | `%w` used outside `fmt.Errorf` |

`go vet`'s printf analyzer catches all of these when the format is a constant. In `main.go` the bad formats are
stored in variables only so that `go vet ./fmt_formatting` stays clean.

### 6. `Formatter` for full control

`Format(f fmt.State, verb rune)` receives the verb and lets you query `f.Flag('+')`, `f.Width()`, and `f.Precision()`.
This is how libraries implement a verbose `%+v` (for example stack traces). You become responsible for every verb,
including padding. `fmt.FormatString(f, verb)` (Go 1.20) rebuilds the original directive (e.g. `%-14s`) so you can
delegate or report it.

## Run it

```bash
go run ./fmt_formatting
```

On Windows, use Windows Terminal (UTF-8) so `°` and `é` render correctly; the legacy console code page may garble them.

Expected output:

```text

== 1. %v family on a struct ==
%v  {Perry 30}
%+v {Name:Perry Age:30}
%#v main.rawUser{Name:"Perry", Age:30}
%T  main.rawUser

== 2. Width, precision, flags, argument indexes ==
[   3.142] [42      ] [00000042] [+42] [ff] [FF] [0xff]
[     7] [2.72]
hello world hello
"tab\t" 'é' "\u00e9"
47 6f 21 | 476f21

== 3. Stringer and method sets ==
21.5°C 21.5°C
{Perry 30}
User(Perry)
%!d(main.Celsius=21.5)

== 4. error beats Stringer, %#v uses GoString ==
status-error
Token(***) | Token(***) | Token(***) | Token{Secret:"***"}

== 5. Avoiding String() recursion ==
P{1 2}

== 6. Panics and nil inside String ==
<nil>
<nil>
Node:7
%!v(PANIC=String method: runtime error: index out of range [0] with length 0)

== 7. Formatter takes full control ==
123.45 TWD
Money{Cents:12345 Currency:TWD}
[    123.45 TWD] [123.45 TWD    ]
%!d(Money=%d)

== 8. Mistakes are printed, not returned ==
%!d(string=hi) %!s(int=3)
1 %!d(MISSING)
1
%!(EXTRA int=2)
100%!(NOVERB)
<nil> %!d(<nil>)

== 9. Maps are sorted, %w only in Errorf ==
map[a:1 b:2 c:3]
save: disk full true
save: %!w(*errors.errorString=&{disk full})

== 10. Append variants reuse a buffer ==
id=7 oktrue done
```

## Common pitfalls

1. **Infinite recursion in `String()`.** `func (p Point) String() string { return fmt.Sprintf("%v", p) }` calls itself
   until the goroutine stack overflows (`fatal error: stack overflow`). Convert to a method-less type first:
   `type plain Point; fmt.Sprintf("%v", plain(p))`. `go vet` warns about the direct form.
2. **Pointer-receiver `String()` not used for values.** `fmt.Println(u)` silently ignores `(*User).String`. The same
   applies to values stored in slices, maps, and struct fields: `[]User` prints raw structs.
3. **Hiding secrets only in `String()`.** `%#v` bypasses `String()` (it uses `GoString()`), and when a `Token` is an
   **unexported** struct field, fmt cannot call its methods through reflection, so `fmt.Printf("%+v", cfg)` prints
   `priv:{Secret:b}` (verified on go1.26.3). Exported fields do get their `String()` called. Hide secrets on the
   containing type too, or use `slog.LogValuer` (see `slog_structured`) for logging.

Also note: `fmt.Sprint`/`fmt.Append` add a space between operands only when **neither** side is a string, so
`fmt.Append(buf, "ok", true)` yields `oktrue`.

## Exercise

Create a type `Duration2 struct{ Seconds int }` that implements `fmt.Formatter` so that:

- `%v` prints a compact form such as `1h2m3s`
- `%+v` prints `Duration2{Seconds:3723}`
- `%s` respects width and the `-` flag (right/left padding), like `Money` does
- `%d` prints the raw seconds, honoring width and the `0` flag (hint: build a new format with `fmt.FormatString` and pass the int to `fmt.Fprintf`)
- any other verb prints `%!<verb>(Duration2=...)`

Then put a `Duration2` inside a struct and print the struct with `%v` and `%+v`. Does your `Format` method run for the field? Why?

## References

- fmt package: https://pkg.go.dev/fmt
- fmt.Formatter: https://pkg.go.dev/fmt#Formatter
- fmt.FormatString: https://pkg.go.dev/fmt#FormatString
- printf vet analyzer: https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/printf
- Source: https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/fmt/print.go
