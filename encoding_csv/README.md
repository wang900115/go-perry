# encoding_csv

Reading and writing CSV with `encoding/csv` (RFC 4180).

- Quoted fields hold commas, `""` quotes and newlines; `\r\n` becomes `\n` even inside quotes; whitespace is part of a field.
- Stream with `Read` until `io.EOF`; `FieldPos`/`InputOffset` locate fields (1-based byte columns).
- `FieldsPerRecord`: `0` locks to the first record, `<0` disables the check; `ErrFieldCount` comes **with** the record and reading can continue.
- Parse failures are `*csv.ParseError` (`errors.Is` with `ErrQuote`, `ErrBareQuote`); `LazyQuotes` relaxes quote rules.
- `ReuseRecord` returns aliased slices: copy before keeping them.
- Excel's UTF-8 BOM is not stripped by the Reader.
- `Writer` quotes only when needed, is buffered (`Flush` + `Error`), and supports `UseCRLF`.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
