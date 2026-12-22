# text/tabwriter: Aligned Text Columns

> Go version used: `go1.27.5` (module declares `go 1.26.3`). `text/tabwriter` has been in the standard library since Go 1.0 and the package doc says it is **frozen** (no new features), so everything here works on any Go version.

## Why learn this

- **CLI output**: `kubectl get pods` / `docker ps` style tables. The Go toolchain itself uses it: `go tool cover -func` (`cmd/cover/func.go`), `go tool objdump` (`cmd/internal/disasm`, with `StripEscape`) and pprof's text reports (`AlignRight`).
- **Debug dumps and reports**: printing a config, metrics or a diff as aligned columns in logs or tests.
- **`gofmt` itself**: `go/printer` aligns struct fields and comments with the same elastic tabstop algorithm.
- It is an `io.Writer` filter, so it builds on `io_reader_writer` and `fmt_formatting`: you keep using `fmt.Fprintf`, and the filter does the alignment.

Docs: https://pkg.go.dev/text/tabwriter · algorithm: Elastic Tabstops (http://nickgravgaard.com/elastictabstops/index.html)

## Core concepts

### 1. Constructor and the five knobs

```go
w := tabwriter.NewWriter(os.Stdout, minwidth, tabwidth, padding, padchar, flags)
fmt.Fprintln(w, "NAME\tSTATUS\tAGE")
w.Flush()
```

| Parameter | Meaning |
| --- | --- |
| `minwidth` | minimal cell width **including** padding |
| `tabwidth` | width of a tab character; only matters when `padchar` is `'\t'` |
| `padding` | added to the widest cell of each column before computing the column width |
| `padchar` | byte used for padding: `' '` for terminals, `'.'` to see it, `'\t'` to emit real tabs |
| `flags` | `AlignRight`, `Debug`, `DiscardEmptyColumns`, `TabIndent`, `FilterHTML`, `StripEscape` |

A common terminal setting is `NewWriter(os.Stdout, 0, 8, 2, ' ', 0)`; `go tool cover -func` uses `NewWriter(out, 1, 8, 1, '\t', 0)`. Negative widths panic. With `padchar == '\t'`, `Init` clears `AlignRight`, and the output only looks right if the viewer's tab width equals `tabwidth`.

### 2. Cells are tab-terminated, not tab-separated

The Writer splits input into cells ending in `\t` (or `\v`) and lines ending in `\n` (or `\f`). The package doc says it plainly: "Column cells must be tab-terminated, not tab-separated: non-tab terminated trailing text at the end of a line forms a cell but that cell is not part of an aligned column."

So `"a\tb\tc\n"` has two aligned columns (`a`, `b`) and a free trailing cell `c`. That is fine for a left-aligned last column, but if you need the last column padded (`AlignRight`, a `Debug` bar after it, a border), write `"a\tb\tc\t\n"`.

### 3. Column blocks: contiguous lines only

A column is the set of cells at position *k* in **contiguous** lines. If a line has fewer cells, or is blank, the column ends there and the next lines start a fresh block with its own width. This is the "elastic" part: widths adapt locally instead of to the whole file.

Practical result: one short line in the middle (a blank separator, a `"---"` line without tabs) splits your table into two differently aligned halves. Use `\f` when you **want** that, and keep every row's cell count equal when you don't.

### 4. Buffering, `Flush`, and when bytes are written

The width of a column depends on lines that have not been written yet, so the Writer buffers. It emits data only when a block cannot change any more:

- a line ends with no tab-terminated cells (the internal check is "previous line has only one cell"),
- a `\f` formfeed (prints as a newline and ends all columns),
- `Flush()`.

`Flush` returns the first error from the underlying writer. `Write` errors are reported too, but `fmt.Fprintln(w, ...)` usually goes to a buffer, so the error you actually see comes from `Flush`. For a huge table with no break the whole table sits in memory until `Flush`.

A `Writer` is not safe for concurrent use: build the table in one goroutine.

### 5. Width = rune count

`cell.width` is counted in runes (`utf8.DecodeRune`); the doc says the Writer "assumes that all Unicode code points have the same width". On a terminal that is wrong for:

- **East Asian wide / fullwidth characters** (Chinese, Japanese, Korean, `Ｇｏ`): 1 rune, 2 columns,
- **combining marks** (`e` + U+0301): 2 runes, 1 column,
- **ANSI escape codes** (`\x1b[31m`): several runes, 0 columns,
- emoji (often 2 columns, sometimes several runes).

Fixes: pad yourself using a display-width function (`golang.org/x/text/width` or the third-party `github.com/mattn/go-runewidth`, both outside the standard library), or keep colors out of the aligned cells (color the whole line after formatting, or give every cell in the column the same escape-code overhead). I have not checked whether `Escape` can make ANSI codes zero-width: the doc says escaped width is "computed excluding the Escape characters", i.e. the text inside still counts, so it does **not** help here.

### 6. Escape, HTML filtering, soft tabs

- `tabwriter.Escape` (`0xff`, a **byte** constant) brackets text whose tabs and newlines must be kept literally inside a cell. `StripEscape` removes the `0xff` bytes from the output. `0xff` never appears in valid UTF-8, which is why it was chosen.
- `FilterHTML` treats `<tags>` as width 0 and `&entities;` as width 1.
- `\v` (vertical, "soft" tab) terminates a cell like `\t`; with `DiscardEmptyColumns`, columns that are empty and terminated only by `\v` are dropped.

## Full example

`main.go` in this directory (`go run .`):

1. A `kubectl`-style table.
2. Tab-separated vs tab-terminated rows, shown with `Debug`.
3. Column blocks broken by a short line and by a blank line (the example from the package doc).
4. `AlignRight` and what happens to a row without a trailing tab.
5. `minwidth`, `padding` and `padchar` (including `'\t'`).
6. `\f` sections with independent widths.
7. Output is empty before `Flush`.
8. When the buffered output is emitted.
9. Rune-count widths vs fullwidth, combining and ANSI text.
10. `Escape`/`StripEscape` and the `string(tabwriter.Escape)` mistake.

### Expected output

Notes: `^[` below stands for the invisible ESC byte (`0x1b`). Section 10 contains a real tab between `has` and `tab`. In section 9 the alignment is correct by rune count but looks wrong on a real terminal: that is the point.

```text

== 1. basic table ==
NAME      STATUS            RESTARTS  AGE
api-7c9f  Running           0         3d
worker-1  CrashLoopBackOff  12        45m
db        Running           1         120d

== 2. tab-terminated vs tab-separated ==
separated:.|a.....|bbbbbbb
separated:.|aaaaa.|b
-- with a trailing tab, the last column is aligned too:
terminated:.|a.....|bbbbbbb.|
terminated:.|aaaaa.|b.......|

== 3. column blocks ==
aaaa.|bbb.|d
aa...|b...|dd
a....|
aa...|cccc.|eee
-- a blank line splits the table into two blocks:
id.|name.|
1..|x....|

1000000.|longer-name.|

== 4. AlignRight ==
             item| qty|  price|
            apple|   3|   1.50|
       watermelon|  12| 129.00|
 no trailing tab:|   7|3.25

== 5. minwidth / padding / padchar ==
-- minwidth=0 padding=1
a...b.
ccc.d.
-- minwidth=6 padding=1
a.....b.....
ccc...d.....
-- minwidth=0 padding=4
a......b....
ccc....d....
-- padchar='\t' output bytes: "a\t\tb\t\nccccccccc\td\t\n"

== 6. formfeed sections ==
short.x.
a.....y.
a-much-longer-key.z.
b.................w.

== 7. Flush is required ==
bytes before Flush: 0
bytes after Flush:  22

== 8. when output is emitted ==
after 2 tabbed lines: 0 bytes
after a plain line:   29 bytes
after next tabbed:    29 bytes
after Flush:          34 bytes

== 9. width is counted in runes ==
Go           |ascii, 2 runes, 2 columns            |
Ｇｏ           |fullwidth, 2 runes, 4 columns        |
café        |combining accent, 5 runes, 4 columns |
^[[31mred^[[0m |ANSI color, 12 runes, 3 columns      |
rune counts: 2 5 12

== 10. Escape ==
string(rune(Escape)) = "\u00ff", string([]byte{Escape}) = "\xff"
plain...|cell.|
has	tab.|cell.|
without StripEscape: "\xffx\xff y \n"
```

## Common pitfalls

1. **Forgetting `Flush`** (or calling it before the last write, or ignoring its error). Output is silently missing or cut off. Use `defer w.Flush()` only if you don't need the error; otherwise `if err := w.Flush(); err != nil { ... }` at the end.
2. **Mixing separated and terminated rows / uneven cell counts.** A header written as `"A\tB\n"` and rows as `"x\ty\t\n"`, a blank line, or a row with a missing field breaks the column block, so the table aligns in pieces. `AlignRight` does nothing to a last cell without a trailing `\t`.
3. **Assuming display width.** Chinese text, fullwidth characters, emoji, combining accents and ANSI colors are measured in runes, so the columns drift on a terminal. The same mistake hides in `string(tabwriter.Escape)`: converting a `byte` constant with `string(...)` produces the rune U+00FF (2 bytes in UTF-8), not the `0xff` escape byte. Use `string([]byte{tabwriter.Escape})`; `go vet` does not flag the conversion because `byte` is exempt from its `stringintconv` check (verified with go1.27.5).

## Exercise

Write a `printTable(w io.Writer, headers []string, rows [][]string, rightAlign map[int]bool) error` helper (no answer provided):

1. Use `text/tabwriter` under the hood and return the `Flush` error.
2. Columns listed in `rightAlign` are right-aligned, others left-aligned. Hint: `AlignRight` applies to the whole Writer, so think about how to mix both (two passes? padding numbers yourself with `fmt.Sprintf("%*s", ...)` after computing widths?).
3. Rows with fewer cells than `headers` must still align (fill with an empty string), and rows with more cells must return an error.
4. Add an optional separator line under the header made of `-` characters as wide as each column, without breaking the column block.
5. Test it with an `errWriter` that fails after N bytes, and with a row containing the two CJK characters `"\u540d\u7a31"`: explain in a comment why it misaligns.

## Suggested directory

`text_tabwriter/`
