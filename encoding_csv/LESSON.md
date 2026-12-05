# encoding/csv: Reading and Writing CSV Correctly

> Go version used: `go1.26.3`. Everything in the example works on Go 1.19+ (`Reader.FieldPos` was added in Go 1.17, `Reader.InputOffset` in Go 1.19).

## Why learn this

CSV is still the most common format for moving tabular data between systems and people:

- Import/export features ("download as CSV", "upload a spreadsheet") in admin panels
- Reports opened in Excel, data dumps from databases, bank statements, logs from other teams
- Seed data and fixtures for tests

Splitting lines with `strings.Split(line, ",")` breaks as soon as a field contains a comma, a quote or a newline.
`encoding/csv` implements RFC 4180 and streams records from any `io.Reader` (this builds on `io_reader_writer` and `bufio_scanner`).

Docs: https://pkg.go.dev/encoding/csv · RFC 4180: https://www.rfc-editor.org/rfc/rfc4180

## Core concepts

### 1. The format (what the Reader accepts)

- Records are separated by newlines; fields by `Comma` (default `,`).
- A field wrapped in `"` is a **quoted field**: it may contain commas, newlines, and `""` (an escaped quote).
- **`\r\n` becomes `\n` everywhere, including inside quoted fields**, so output does not depend on whether the file came from Windows.
- Blank lines are skipped. **Whitespace is part of the field** unless `TrimLeadingSpace` is set (there is no "trim trailing").

### 2. `Read` vs `ReadAll`

- `ReadAll` loads every record into memory: fine for small files.
- `Read` returns one record per call and `io.EOF` at the end: use it for large files. Internally the Reader wraps the input in a `bufio.Reader` and reads line by line, so memory use is roughly one record.
- `FieldPos(i)` gives the line and column where field `i` of the last record started, and `InputOffset()` the byte offset of the reader. Columns are **1-based byte indexes**, not rune counts.

### 3. Reader options

| Field | Effect |
| --- | --- |
| `Comma` | delimiter, e.g. `';'` (common in European Excel exports) or `'\t'` for TSV |
| `Comment` | lines **starting** with this rune are skipped |
| `FieldsPerRecord` | `>0` exact count; `0` (default) locks to the first record's count; `<0` no check |
| `LazyQuotes` | accept a bare `"` in an unquoted field and a non-doubled `"` in a quoted field |
| `TrimLeadingSpace` | drop leading whitespace in each field |
| `ReuseRecord` | may return a slice sharing the backing array of the previous call (fewer allocations) |

### 4. Errors

- Parse problems return `*csv.ParseError{StartLine, Line, Column, Err}`, which has `Unwrap`, so `errors.Is(err, csv.ErrQuote)`, `csv.ErrBareQuote` and `csv.ErrFieldCount` work (ties back to `error_wrapping`).
- **`ErrFieldCount` is special: `Read` returns the record together with the error**, and reading can continue. Other parse errors usually mean you should stop.

### 5. Writer

- Quotes a field only when needed: it contains `Comma`, `"`, `\r`, `\n`, or starts with a space/tab (and a few other cases, see `fieldNeedsQuotes` in `$GOROOT/src/encoding/csv/writer.go`).
- Output is **buffered** (`bufio.Writer` inside). Always `Flush()` and then check `Error()`; `WriteAll` flushes for you.
- Default line ending is `\n`; set `UseCRLF = true` for strict RFC 4180 or for some Windows tools.

## Example

`main.go` (run with `go run .`). The output is deterministic.

Expected output:

```text
== 1. RFC 4180 quoting ==
2 fields: ["name" "note"]
2 fields: ["perry" "likes Go, a lot"]
2 fields: ["o\"neil" "line1\nline2"]
2 fields: ["  spaced  " "kept"]

== 2. streaming with Read ==
["id" "amount"] (field 1 at line 2 col 4, offset now 32)
["1" "10"] (field 1 at line 3 col 5, offset now 39)
["2" "25"] (field 1 at line 4 col 5, offset now 46)

== 3. FieldsPerRecord and ErrFieldCount ==
ok  row ["a" "b" "c"]
ok  row ["1" "2" "3"]
bad row ["4" "5"]: record on line 3: wrong number of fields
ok  row ["6" "7" "8"]
FieldsPerRecord=-1: 4 records, err = <nil>

== 4. ParseError and LazyQuotes ==
strict: line 2 col 5: bare " in non-quoted-field (ErrBareQuote=true ErrQuote=false)
lazy:   [["id" "title"] ["1" "a \"quoted\" word"]] err=<nil>
strict: line 2 col 17: extraneous or missing " in quoted-field (ErrBareQuote=false ErrQuote=true)
lazy:   [["id" "title"] ["1" "unterminated\n"]] err=<nil>

== 5. ReuseRecord aliasing ==
ReuseRecord=false kept: [["x" "1"] ["y" "2"] ["z" "3"]]
ReuseRecord=true  kept: [["z" "3"] ["z" "3"] ["z" "3"]]

== 6. UTF-8 BOM ==
raw header[0] = "\ufeffid", equals "id": false
trimmed header[0] = "id", equals "id": true

== 7. Writer ==
bytes before Flush: 0
id,comment
1,plain
2,"has, comma"
3,"say ""hi"""
4,"two
lines"
5," leading space"
6,
UseCRLF: "a,b\r\nc,d\r\n"
```

## Common pitfalls

1. **Ignoring the record returned with `ErrFieldCount`, or treating every error the same.** A loop that does `if err != nil { continue }` silently drops short rows, and one that does `if err != nil { break }` stops at the first bad row.
   Decide per error with `errors.Is(err, csv.ErrFieldCount)` and log `ParseError.Line`.
2. **Keeping records while `ReuseRecord = true`.** Every kept slice points to the same backing array (section 5 prints `z,3` three times).
   Copy with `slices.Clone(rec)` before storing it (see `slice_internals`).
3. **The UTF-8 BOM from Excel.** "CSV UTF-8" files saved by Excel on Windows start with `EF BB BF`; the first header becomes `"\ufeffid"` and `header[0] == "id"` is false.
   Strip it before parsing (for example with a small `bufio.Reader` that peeks 3 bytes). When **writing** CSV for Excel users, some teams write a BOM on purpose so Excel detects UTF-8; I am not certain this is needed for every Excel version.
4. (Bonus) **Forgetting `Flush`.** Section 7 shows 0 bytes in the buffer before `Flush`: without it the file can be empty or truncated.

Security note: `encoding/csv` does not protect against **CSV/formula injection** (a cell like `=HYPERLINK(...)` is executed by spreadsheet apps). If users can put text into an export, sanitize cells starting with `=`, `+`, `-`, `@` yourself.
See OWASP: https://owasp.org/www-community/attacks/CSV_Injection

## Exercise

Write a small CSV import tool, `func Import(r io.Reader) (rows []Order, report Report, err error)`, for a file with header `id,customer,amount,created_at`:

- Strip an optional UTF-8 BOM, and accept both `,` and `;` as delimiters by detecting which one appears in the header line.
- Map columns by **header name**, not by position, so reordered columns still work; return an error if a required column is missing.
- Parse `amount` with `strconv.ParseFloat` and `created_at` with `time.Parse` (see `strconv_parsing` and `time_values`).
- Do not stop on bad rows: collect them in `Report` with the line number (`FieldPos` or `ParseError.Line`) and the reason. Stop only on errors after which reading cannot continue.
- Stream with `Read` and `ReuseRecord = true`, and make sure nothing you keep aliases the reused slice.
- Then write an `Export(w io.Writer, rows []Order) error` that neutralizes formula injection, and check that `Import(Export(rows))` gives the same rows back.

## References

- encoding/csv package: https://pkg.go.dev/encoding/csv
- Reader: https://pkg.go.dev/encoding/csv#Reader
- ParseError: https://pkg.go.dev/encoding/csv#ParseError
- Writer: https://pkg.go.dev/encoding/csv#Writer
- RFC 4180: https://www.rfc-editor.org/rfc/rfc4180
- OWASP CSV Injection: https://owasp.org/www-community/attacks/CSV_Injection
