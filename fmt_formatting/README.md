# fmt_formatting

How the `fmt` package decides what to print.

- `%v` / `%+v` (field names) / `%#v` (Go syntax) / `%T` (type); pointers to structs print as `&{...}`; map keys are printed sorted.
- `String()` is used only if it is in the operand's method set: a pointer-receiver `String` is ignored when you print a value.
- `String()` is used only for string-compatible verbs (`%v %s %q %x %X`); `%d` prints the underlying number.
- Calling `Sprintf("%v", t)` inside `t.String()` recurses forever; format the underlying type instead.
- Priority: `Formatter` > `GoStringer` (only for `%#v`) > `error` > `Stringer`.
- Implementing `fmt.Formatter` gives full control over verbs, flags (`+`, `-`, `#`) and width/precision.
- Width, precision, flags, `*` widths and `%[n]` argument indexes.
- Mistakes do not panic: `%!d(string=hi)`, `%!d(MISSING)`, `%!(EXTRA int=2)`, `%!(NOVERB)`; `go vet` catches them at build time.
- A panic inside `String()` on a nil pointer receiver is recovered and printed as `<nil>`.
- `Print` vs `Println` spacing rules, `fmt.Append`/`Appendf` (Go 1.19+).

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
