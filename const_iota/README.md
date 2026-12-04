# const_iota

Go constants and `iota`: untyped vs typed constants, default types, exact compile-time arithmetic, and enum/bit-flag patterns.

- Untyped constants have arbitrary precision; they only need to fit when they are finally given a type (`1 << 80` is fine until you pass it to `fmt.Println`).
- Each untyped kind has a default type: int, float64, rune (int32), complex128, string, bool.
- An untyped constant adapts to the context (`5 * time.Second`); a typed one does not (`int(5) * time.Second` does not compile).
- `iota` starts at 0 in every `const` block and increases once per line (ConstSpec), not per name.
- Patterns: `Type = iota` enums with a `String()` method, a zero value meaning "unknown", `_` to skip, `1 << iota` bit flags, `1 << (10 * iota)` sizes.
- Pitfalls: overflow at the point of use, `1 << n` with a variable `n` taking the type of its context (`float64(1 << n)` does not compile), and constant vs run-time float results.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
