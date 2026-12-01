# strconv_parsing

Converting between strings and numbers, bools, and quoted strings with `strconv`.

- `Atoi(s)` is `ParseInt(s, 10, 0)`: no surrounding spaces allowed, a leading `+` is fine, `"08"` is 8.
- `base` 0 reads Go literal prefixes (`0x`, `0o`, `0b`, legacy leading `0`) and `_` separators; an explicit base rejects both.
- `bitSize` sets the allowed range, but the result is always `int64`/`uint64`. Out of range gives the **clamped** value plus `ErrRange`.
- Every parse error is a `*strconv.NumError`; check it with `errors.Is(err, strconv.ErrSyntax / ErrRange)` or `errors.As`.
- `ParseFloat` accepts `inf`, `NaN`, hex floats and `_`; overflow is `±Inf` + `ErrRange`, underflow is `0` with **no error**.
- `FormatFloat(f, fmt, -1, bitSize)` prints the shortest string that round-trips; `bitSize` 32 matters for `float32` values.
- `ParseBool` accepts only `1 t T TRUE true True 0 f F FALSE false False`.
- `Quote`/`QuoteToASCII`/`Unquote` follow Go literal syntax.
- `Append*` functions reuse a buffer; `Itoa` of 0..99 does not allocate.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
