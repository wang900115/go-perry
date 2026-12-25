# text_tabwriter

Aligned text columns with `text/tabwriter` (elastic tabstops), the way `kubectl get`, `docker ps` and `go doc` print tables.

- `tabwriter.NewWriter(out, minwidth, tabwidth, padding, padchar, flags)`; write tab-separated text, then **always call `Flush`** (nothing is printed before it, and it returns the underlying write error).
- Cells are tab-**terminated**: text after the last `\t` of a line is not part of an aligned column. End every row with `\t` when the last column must be aligned (required for `AlignRight`).
- A column is a run of **contiguous** lines that have a cell at that position: a blank line or a line with fewer cells starts a new block with its own widths.
- `minwidth` includes padding; `padding` is added to the widest cell; `padchar '\t'` emits real tabs and ignores `AlignRight`.
- `\f` acts as a newline that ends all columns (independent sections); the `Debug` flag prints `|` between columns.
- The Writer buffers until a column block can no longer change (a line without tab-terminated cells, `\f`, or `Flush`).
- Width is counted in **runes**: fullwidth/CJK characters, combining marks and ANSI color codes misalign the output on a terminal.
- `Escape` (`0xff`) protects tabs inside a cell; build it with `string([]byte{tabwriter.Escape})`, not `string(tabwriter.Escape)` (that is the 2-byte rune U+00FF).

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
