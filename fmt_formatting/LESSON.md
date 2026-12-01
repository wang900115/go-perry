# fmt Formatting: Verbs, Flags, Stringer, Formatter, and fmt's Error Strings

> Go version used: `go1.26.3`. Everything here works on Go 1.19+ (`fmt.Append`/`Appendf` were added in 1.19; the rest is much older).

## Why learn this

`fmt` is the first package everyone uses and the last one most people read the docs for. Knowing its rules pays off in:

- Log lines and error messages that are readable (`%+v`, `%q`, `%w`)
- Debug dumps that show the real type and structure (`%#v`, `%T`)
- Domain types that print nicely (`String()` on enums, IDs, money)
- Hiding secrets from logs (`String`/`GoString` on a token type)
- Tables and reports with aligned columns (width, precision, `-` flag)
- Avoiding a stack overflow from a recursive `String()` method

Docs: https://pkg.go.dev/fmt

## Core concepts

### 1. The general verbs

| Verb | Meaning | `Point{1, 2}` |
| --- | --- | --- |
| `%v` | default format | `{1 2}` |
| `%+v` | adds struct field names | `{X:1 Y:2}` |
| `%#v` | Go-syntax representation | `main.Point{X:1, Y:2}` |
| `%T` | Go-syntax type | `main.Point` |

A pointer to a struct prints as `&{1 2}` at the top level (deeper pointers print as hex addresses).
Maps are printed with **sorted keys** (since Go 1.12), so `%v` of a map is deterministic even though iteration order is not.
A nil slice prints as `[]` with `%v` but as `[]int(nil)` with `%#v`; this is how you tell nil from empty.

### 2. How fmt picks a representation

For each operand, fmt checks these in order (from https://pkg.go.dev/fmt#hdr-Printing, "Except when printed using the verbs %T and %p..."):

1. If the operand implements **`Formatter`** (`Format(f fmt.State, verb rune)`), it is called for every verb. Nothing else applies.
2. If the verb is `%#v` and the operand implements **`GoStringer`** (`GoString() string`), that is used.
3. If the verb is valid for a string (`%s %q %v %x %X`), then:
   - if the operand is an **`error`**, `Error()` is used;
   - else if it implements **`Stringer`** (`String() string`), `String()` is used.
4. Otherwise fmt uses reflection to print the underlying value.

Consequences:

- `%d` on a `Level` with a `String` method prints the number, because `%d` is not a string verb.
- A type with both `Error()` and `String()` prints its `Error()` text.
- `%x` on a Stringer hex-encodes the **string** (`INFO` becomes `494e464f`).

### 3. Method sets decide whether String is found

fmt receives your value as an `any` and does a type assertion `v.(fmt.Stringer)` internally
(see `handleMethods` in https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/fmt/print.go).
A type assertion only sees the **method set** of the dynamic type:

- `func (l Level) String()`: both `Level` and `*Level` have it.
- `func (u *User) String()`: only `*User` has it. `fmt.Println(u)` prints the raw struct, **including unexported fields**.

This ties back to `interface_values` and `struct_embedding` in this repo: an interface value stores (type, data), and only the methods of that type count.

### 4. The recursion trap

```go
func (t Temp) String() string { return fmt.Sprintf("%v°C", t) } // calls t.String() again, forever
```

`%v` sees a Stringer and calls `String`, which calls `Sprintf`, which calls `String`... until the goroutine stack
hits its maximum (1 GB on 64-bit by default) and the program dies with `fatal error: stack overflow`, which cannot be recovered.
Fix: convert to a type without the method (`float64(t)`, `int(l)`), or define `type plain Temp` and format `plain(t)`.
`go vet` has a check for some of these (`fmt.Sprintf format %v with arg t causes recursive (main.Temp).String method call`).

### 5. fmt.Formatter: full control

`fmt.State` gives you `Flag(c int) bool`, `Width() (int, bool)`, `Precision() (int, bool)`, and it is an `io.Writer`.
Once you implement `Format`, fmt no longer handles width or flags for you, and any verb you do not handle prints whatever you
write (or nothing). The example's `Money` type handles `%v %+v %10v %-10v %d` and reports other verbs the way fmt does.
Popular libraries use this to make `%+v` print extra detail (for example a stack trace on errors).
Go 1.20 added `fmt.FormatString(state, verb)`, which rebuilds the directive (like `%-10v`) so you can delegate to `Sprintf`.

### 6. Width, precision, flags, argument indexes

```
%[flags][width][.precision]verb
flags: '+' sign, '-' left-justify, '#' alternate form (0x, 0b, Go syntax), ' ' space, '0' zero padding
```

- `%8.3f` width 8, 3 decimals; `%.3s` truncates a string to 3 **runes**; `%5d`/`%-5d`/`%05d` pad.
- `%*d` takes the width from the argument list.
- `%[2]s %[1]s` picks arguments by 1-based index; `%d %[1]x` reuses the same argument.
- Width counts **runes**, not display columns, so CJK text in a table will not line up perfectly (see `string_utf8`).

### 7. Mistakes print, they do not panic

| Problem | Output |
| --- | --- |
| wrong type | `%!d(string=hi)` |
| missing argument | `%!d(MISSING)` |
| extra argument | `%!(EXTRA int=2)` |
| unknown verb | `%!z(int=3)` |
| `%` at end | `%!(NOVERB)` |

`go vet` (run automatically by `go test`) catches these at build time for constant format strings, including your own
`Printf`-style wrappers. If a `String()` or `Error()` method panics, fmt recovers and prints
`%!v(PANIC=String method: ...)`; if the receiver is a **nil pointer**, it prints `<nil>` instead.

### 8. Print vs Println, and the Append functions

- `Print` adds a space only between two operands when **neither is a string**: `Print("a","b",1,2,"c")` prints `ab1 2c`.
- `Println` always adds spaces and a newline.
- `Sprint*` return a string, `Fprint*` write to an `io.Writer`, `Append*` (Go 1.19+) append to a `[]byte` (useful to avoid an extra allocation when building a buffer).

## Complete example

`main.go` in this directory. Run it with:

```bash
go run .
```

Expected output (verified with go1.26.3; also cross-compiled with `GOOS=windows`):

```text

== 1. %v, %+v, %#v, %T ==
{1 2} | {X:1 Y:2} | main.Point{X:1, Y:2} | main.Point
&{1 2} | &{X:1 Y:2}
map[a:1 b:2 c:3] (map keys are printed sorted)
<nil> [] []int(nil) 0

== 2. Stringer and method sets ==
INFO Level(7)
DEBUG
{perry hidden}
User<perry>
1 INFO "INFO" 494e464f

== 3. Recursion trap ==
36.6°C

== 4. GoStringer and Formatter ==
****** | ****** | Secret("******")
[123.45] [TWD 123.45] [    123.45] [123.45    ] [12345] [%!x(Money=12345)]

== 5. Priority: Formatter > error > Stringer ==
not found: user:42
not found: user:42 | not found: user:42
load profile: not found: user:42 | errors.As: true

== 6. Width, precision, flags, argument index ==
[   42] [42   ] [00042] [+42] [ff] [0xff] [10] [101]
[   3.142] [2.50    ] [1.234568e+05] [1.2e-05] [1e+08]
[        go] [go        ] [gol] ["tab\t"] [47 6f] [U+4E16]
[     7] [7     ]
hello world hello
10 a 12 0b1010

== 7. Mistakes become text, not panics ==
"%d"    -> %!d(string=hi)
"%d %d" -> 1 %!d(MISSING)
"%d"    -> 1%!(EXTRA int=2)
"%z"    -> %!z(int=3)
"%"     -> %!(NOVERB)
<nil>
[Node(1) <nil>]

== 8. Print vs Println spacing, Sprint/Fprint/Append ==
ab1 2c
a b 1 2 c
id=7 ok 7
```

## Common pitfalls

1. **Pointer-receiver `String` and printing a value.** `fmt.Println(u)` ignores `func (u *User) String()` and dumps every field,
   which can leak data (passwords, tokens) into logs. Use a value receiver for `String` unless the type must not be copied, or always print `&u`.
2. **Recursive `String`.** Using `%v`/`%s`/`Sprint(t)` on the receiver inside its own `String` method overflows the stack. Convert to the underlying type first.
3. **Assuming `String` is used for every verb.** `%d`, `%f` and friends skip `String`; `%x` uses it and hex-encodes the result.
   And a `Formatter` takes over completely: if you forget a verb or flag, fmt will not fill it in for you.

## Exercise

Build a `Matrix` type (`[][]float64`) that implements `fmt.Formatter`:

- `%v` prints one row per line with columns right-aligned to the widest number.
- The precision from the directive controls decimals (`%.2v` gives 2 decimals; default 1).
- `%+v` adds a header line like `Matrix 2x3`.
- `%#v` prints valid Go syntax that you could paste back into a program.
- Any other verb prints in fmt's style, e.g. `%!d(Matrix=2x3)`.

Bonus: give a `Token` type `String` and `GoString` methods so that it is redacted in `%v`, `%s`, `%#v` **and** inside a struct printed with `%+v`.
Then check what `json.Marshal` does with it, and explain why.

## References

- fmt package: https://pkg.go.dev/fmt
- fmt.Formatter: https://pkg.go.dev/fmt#Formatter
- fmt.FormatString: https://pkg.go.dev/fmt#FormatString
- Method sets (spec): https://go.dev/ref/spec#Method_sets
- vet printf analyzer: https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/printf
- fmt source: https://cs.opensource.google/go/go/+/refs/tags/go1.26.3:src/fmt/print.go
