# iota_enums

Constants, `iota` and enum-like types in Go.

- `iota` is the index of the ConstSpec line in a `const` block: it resets in each block and counts every line, even ones that do not use it.
- A line without an expression repeats the previous one; `_` skips a value; `1 << iota` gives bit flags and `1 << (10 * iota)` gives KB/MB/GB.
- Untyped constants are arbitrary precision (`1 << 100` is fine); overflow is a compile error only when the value is converted to a real type.
- A defined type (`type Status uint8`) plus a hand-written `String()` makes an enum; keep the zero value as an "unknown" sentinel.
- Go enums are open: any `uint8` converts to `Status`, so validate values from outside (`ParseStatus`, `StatusFromInt`).
- Bit-flag sets with `Has`/`Set`/`Clear` (`&^`)/`Toggle`.
- `MarshalText`/`UnmarshalText` make JSON (including map keys) use names instead of numbers.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
