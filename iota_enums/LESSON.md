# Constants, iota and Enums in Go

> Go version used: `go1.26.3`. Everything in the example works on Go 1.13+ (`errors.Is` and `%w` were added in Go 1.13; `encoding/json` has used `MarshalText` for map keys since Go 1.7).

## Why learn this

Go has no `enum` keyword, yet enums are everywhere in real code:

- Order/account states, log levels, HTTP-like status codes, protocol message kinds
- Permission sets and feature flags packed into one integer
- Values that cross a boundary: stored in a database column, sent as JSON, read from a config file

The standard library uses the same pattern you will learn here: `time.Weekday`, `time.Month`, `os.FileMode`, `reflect.Kind`, `slog.Level`.
Getting it right means understanding how `const` and `iota` work, what "untyped constant" means, and the fact that **Go enums are not closed**: the compiler will happily build `Status(42)`.

Docs: https://go.dev/ref/spec#Iota · https://go.dev/ref/spec#Constants

## Core concepts

### 1. `iota` rules

- Inside a `const` block, `iota` is the **index of the ConstSpec** (the line), starting at 0.
- It **resets to 0 in every new `const` block**.
- It increases on **every line**, even lines that do not mention `iota` (see `d0 = "x"` in the example).
- Names on the **same line share the same `iota`** (`c0, c1 = iota, iota * 10`).
- `_` discards a value, which is how you skip 0 or reserve a slot.

### 2. Implicit repetition

A ConstSpec without type and expression **repeats the previous type and expression list** (with the new `iota`). That is why

```go
const (
	KB ByteSize = 1 << (10 * iota)
	MB
	GB
)
```

gives every name the type `ByteSize` and the expression `1 << (10 * iota)`. The number of names must match the repeated list (`_, _` after `c0, c1 = ...`).

Common expressions:

| Expression | Values | Use |
| --- | --- | --- |
| `iota` | 0, 1, 2, ... | plain enums |
| `iota + 1` | 1, 2, 3, ... | when 0 must not be a valid value |
| `1 << iota` | 1, 2, 4, 8, ... | bit flags |
| `1 << (10 * iota)` (after `_`) | 1024, 1048576, ... | KB, MB, GB |

### 3. Untyped vs typed constants

- `const huge = 1 << 100` is an **untyped** constant. Constant arithmetic is done at **arbitrary precision** by the compiler (the spec requires at least 256 bits for integers), so `huge >> 98` is just `4`.
- An untyped constant gets a type only when it is used: assigned to a variable (default type: `int`, `float64`, `rune`/`int32`, `complex128`), passed as an argument, or converted. The same `100` can become an `int8` or a `float64`.
- **Overflow is checked at that moment, at compile time**: `fmt.Println(1 << 100)`, `fmt.Println(math.MaxUint64)` and `const typed int8 = 200` do not compile. This cannot be shown at run time, which is why the example keeps them as comments; `uint64(math.MaxUint64)` is the fix.
- `1 / 3` is **integer** division of untyped integer constants (`0`), while `1 / 3.0` is an untyped float constant.
- A **typed** constant (`const KB ByteSize = ...`) behaves like a value of that type: no implicit conversion to `int` or `float64`.

### 4. Enum = defined type + constants + `String()`

```go
type Status uint8

const (
	StatusUnknown Status = iota // zero value: invalid sentinel
	StatusPending
	StatusActive
	StatusSuspended
	statusCount // unexported, for range checks
)
```

- A **defined type** stops you from mixing statuses with plain ints by accident (a variable of type `int` is not assignable to `Status`).
- Reserve the **zero value** for "unknown": a forgotten struct field, a zeroed row, or a missing JSON field is then detectable instead of silently meaning "pending".
- A hand-written `String()` with a name table makes `fmt` print names. Return something like `Status(42)` for unknown numbers (the same style as `time.Weekday`); never index the table without a bounds check.
- A trailing unexported `statusCount` gives you the range for loops and validation. The example also has a compile-time check that the name table has exactly `statusCount` entries.
- Many projects generate `String()` with `golang.org/x/tools/cmd/stringer`; the hand-written version shows what it produces.

### 5. Go enums are open: validate at the boundary

Any value of the underlying type converts to the enum type: `Status(42)`, and worse, `Status(n)` for an `int` variable **silently truncates** (258 becomes 2, `active`).
So:

- Provide `ParseStatus(string)` and `StatusFromInt(int)` that return an error, and use them wherever data enters (HTTP, DB, config, flags).
- Check the range on the **original** integer, before converting.
- Add an `IsValid()` method for code that receives a `Status` from elsewhere.
- Decide whether parsing is case-sensitive (the example is) and whether the "unknown" name is accepted (it is rejected).

### 6. Bit-flag sets

With `1 << iota`, each constant is one bit, so a set of flags fits in one integer:

| Operation | Code |
| --- | --- |
| has all of `f` | `p&f == f` |
| set | `p \| f` |
| clear | `p &^ f` (AND NOT, Go's bit-clear operator) |
| toggle | `p ^ f` |

`Has(PermRead|PermExec)` is true only if **both** bits are set. A `String()` that joins flag names (and prints leftover unnamed bits) makes debugging much easier.

### 7. `encoding.TextMarshaler` / `TextUnmarshaler`

- Without them, `encoding/json` writes the number (`"status":2`), which breaks as soon as someone reorders the constants.
- `MarshalText() ([]byte, error)` on a **value** receiver works for both `Status` and `*Status`; `UnmarshalText([]byte) error` must have a **pointer** receiver.
- JSON then writes `"status":"active"`, and the same methods are used for **map keys**, `encoding/xml`, and `flag.TextVar`.
- Validation comes for free: `UnmarshalText` calls `ParseStatus`, the error is returned by `json.Unmarshal` and still matches `errors.Is(err, ErrInvalidStatus)`.
- Once `UnmarshalText` exists, JSON **numbers** for that field are rejected (`cannot unmarshal number`). That is usually what you want, but it is a breaking change for old clients that sent numbers.
- `MarshalText` that rejects invalid values makes `json.Marshal` fail on a zero `Status`. That is strict; some teams prefer to emit `"unknown"` instead.

## Example

`main.go` (run with `go run .`). The output is deterministic.

Expected output:

```text
== 1. iota basics ==
a: 0 1 2
b (new block, implicit repetition): 0 1 2
c (two names per line, _ skips a line): 0 0 2 20
d (iota counts every line): x 1 2

== 2. expressions with iota ==
KB=1024 MB=1048576 GB=1073741824
sizes: 512B 1.50KB 3.50GB 2.00TB

== 3. untyped vs typed constants ==
huge >> 98 = 4
1/3.0 = 0.3333333333333333 | 1/3 = 0
default types: int float64 int32 complex128
same untyped 100: 100 100
uint64(math.MaxUint64) = 18446744073709551615

== 4. enum type with String() ==
zero value: unknown valid: false
all valid: 1=pending 2=active 3=suspended
Status(42): Status(42) valid: false

== 5. validating outside input ==
ParseStatus("active") -> active, err=<nil>
ParseStatus("ACTIVE") -> unknown, err=invalid status: "ACTIVE"
ParseStatus("unknown") -> unknown, err=invalid status: "unknown"
ParseStatus("deleted") -> unknown, err=invalid status: "deleted"
StatusFromInt(3) -> suspended, err=<nil>
StatusFromInt(0) -> unknown, err=invalid status: 0
StatusFromInt(7) -> unknown, err=invalid status: 7
StatusFromInt(258) -> unknown, err=invalid status: 258
naive Status(n) with n=258: active (silent truncation)

== 6. bit flags ==
p=read|write (0011) has write: true has exec: false
clear write, set exec: read|exec (0101)
toggle admin: read|exec|admin
has read|exec: true has read|write: false
none: none | all: read|write|exec|admin | unnamed bits: read|0x30

== 7. JSON via TextMarshaler ==
marshal: {"name":"perry","status":"active"} err=<nil>
unmarshal: {Name:ann Status:suspended} err=<nil>
unmarshal bad name: err = invalid status: "deleted" | is ErrInvalidStatus: true
unmarshal number: err = json: cannot unmarshal number into Go struct field Account.status of type main.Status
marshal zero value: err = json: error calling MarshalText for type main.Status: invalid status: 0
map keys use MarshalText too: {"active":3,"pending":1}
```

## Common pitfalls

1. **Using `iota` as the stored value and then inserting a constant in the middle.** Every value after it shifts by one, so numbers already saved in a database or sent over the network now mean something else.
   Append new constants at the end (before `statusCount`), never reorder, or store names (via `MarshalText`) instead of numbers. If numbers must be stable, write them explicitly.
2. **Making a real state the zero value.** If `StatusActive = iota` is 0, every zeroed struct and every JSON document without a `status` field is "active".
   Reserve 0 for `Unknown`/`Invalid`, or start at `iota + 1`.
3. **Trusting conversions.** `Status(n)` compiles for any integer and truncates non-constant values (`Status(258)` with `n := 258` is `active`); `Status(42)` is a valid Go value that no `switch` handles.
   Convert through `StatusFromInt`/`ParseStatus`, add a `default` case to switches, and check `IsValid()` where values enter your package.
4. (Bonus) **`Has` written as `p&f != 0`.** That means "has any of `f`", which is different from "has all of `f`" when `f` combines several flags.

## Exercise

Write an `OrderState` enum for an online shop and a small state machine around it:

- States: `Unknown` (zero value), `Created`, `Paid`, `Shipped`, `Delivered`, `Cancelled`, with a hand-written `String()` and an unexported count constant.
- `func ParseOrderState(s string) (OrderState, error)` that is case-insensitive and rejects `"unknown"`; wrap a sentinel `ErrInvalidState`.
- `func (s OrderState) CanTransition(to OrderState) bool` with the rules: Created -> Paid or Cancelled, Paid -> Shipped or Cancelled, Shipped -> Delivered. Store the rules as a bit set per state (`map` or array of `uint8` flags built with `1 << state`) and use a `Has`-style check.
- `MarshalText`/`UnmarshalText` so a JSON document `{"id":1,"state":"paid"}` round-trips, and a JSON object keyed by state (`{"paid":3,"shipped":1}`) decodes into `map[OrderState]int`.
- Add a compile-time check that fails if a state is added without a name.
- Bonus: decide what `MarshalText` should do for `Unknown`, and write down why.

## References

- The Go spec, Iota: https://go.dev/ref/spec#Iota
- The Go spec, Constants and constant declarations: https://go.dev/ref/spec#Constants · https://go.dev/ref/spec#Constant_declarations
- The Go blog, Constants: https://go.dev/blog/constants
- Effective Go, Constants (the `ByteSize` example): https://go.dev/doc/effective_go#constants
- encoding.TextMarshaler: https://pkg.go.dev/encoding#TextMarshaler
- encoding.TextUnmarshaler: https://pkg.go.dev/encoding#TextUnmarshaler
- encoding/json Marshal (map keys and TextMarshaler): https://pkg.go.dev/encoding/json#Marshal
- time.Weekday (a standard library enum): https://pkg.go.dev/time#Weekday
- stringer: https://pkg.go.dev/golang.org/x/tools/cmd/stringer
