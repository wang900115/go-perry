// Aligned text columns with text/tabwriter.
//
// Run: go run .
package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
)

func main() {
	basicTable()
	terminatedVsSeparated()
	columnBlocks()
	alignRight()
	paddingOptions()
	formfeedSections()
	flushRequired()
	whenOutputHappens()
	widthPitfalls()
	escapedText()
}

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

// 1. The usual CLI table: every column except the last ends with '\t'.
func basicTable() {
	section("1. basic table")
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tSTATUS\tRESTARTS\tAGE")
	fmt.Fprintln(w, "api-7c9f\tRunning\t0\t3d")
	fmt.Fprintln(w, "worker-1\tCrashLoopBackOff\t12\t45m")
	fmt.Fprintln(w, "db\tRunning\t1\t120d")
	w.Flush() // nothing is printed before this
}

// 2. Cells are tab-TERMINATED. Text after the last tab is not in a column.
// The Debug flag prints '|' between columns to show the cell boundaries.
func terminatedVsSeparated() {
	section("2. tab-terminated vs tab-separated")
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 1, '.', tabwriter.Debug)
	fmt.Fprintln(w, "separated:\ta\tbbbbbbb")
	fmt.Fprintln(w, "separated:\taaaaa\tb")
	w.Flush()
	fmt.Println("-- with a trailing tab, the last column is aligned too:")
	fmt.Fprintln(w, "terminated:\ta\tbbbbbbb\t")
	fmt.Fprintln(w, "terminated:\taaaaa\tb\t")
	w.Flush()
}

// 3. A column is a run of CONTIGUOUS lines that have a cell in that position.
// A line with fewer cells (or a blank line) ends the column block.
func columnBlocks() {
	section("3. column blocks")
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 1, '.', tabwriter.Debug)
	fmt.Fprintln(w, "aaaa\tbbb\td")
	fmt.Fprintln(w, "aa\tb\tdd")
	fmt.Fprintln(w, "a\t")
	fmt.Fprintln(w, "aa\tcccc\teee")
	w.Flush()
	fmt.Println("-- a blank line splits the table into two blocks:")
	fmt.Fprintln(w, "id\tname\t")
	fmt.Fprintln(w, "1\tx\t")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "1000000\tlonger-name\t")
	w.Flush()
}

// 4. AlignRight for numbers. The last cell must still be tab-terminated,
// otherwise it is not right-aligned.
func alignRight() {
	section("4. AlignRight")
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 1, ' ', tabwriter.AlignRight|tabwriter.Debug)
	fmt.Fprintln(w, "item\tqty\tprice\t")
	fmt.Fprintln(w, "apple\t3\t1.50\t")
	fmt.Fprintln(w, "watermelon\t12\t129.00\t")
	fmt.Fprintln(w, "no trailing tab:\t7\t3.25")
	w.Flush()
}

// 5. minwidth, padding and padchar.
func paddingOptions() {
	section("5. minwidth / padding / padchar")
	rows := []string{"a\tb\t", "ccc\td\t"}
	for _, cfg := range []struct {
		name              string
		minwidth, padding int
		padchar           byte
	}{
		{"minwidth=0 padding=1", 0, 1, '.'},
		{"minwidth=6 padding=1", 6, 1, '.'},
		{"minwidth=0 padding=4", 0, 4, '.'},
	} {
		fmt.Println("--", cfg.name)
		w := tabwriter.NewWriter(os.Stdout, cfg.minwidth, 8, cfg.padding, cfg.padchar, 0)
		for _, r := range rows {
			fmt.Fprintln(w, r)
		}
		w.Flush()
	}
	// padchar '\t': output uses real tabs (good for editors, bad for
	// terminals with a different tab width). AlignRight is ignored.
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 8, 1, '\t', tabwriter.AlignRight)
	fmt.Fprintln(w, "a\tb\t")
	fmt.Fprintln(w, "ccccccccc\td\t")
	w.Flush()
	fmt.Printf("-- padchar='\\t' output bytes: %q\n", sb.String())
}

// 6. '\f' ends all columns: each section gets its own widths.
func formfeedSections() {
	section("6. formfeed sections")
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 1, '.', 0)
	fmt.Fprint(w, "short\tx\t\n")
	fmt.Fprint(w, "a\ty\t\f") // \f prints as a newline and flushes
	fmt.Fprint(w, "a-much-longer-key\tz\t\n")
	fmt.Fprint(w, "b\tw\t\n")
	w.Flush()
}

// 7. Forgetting Flush loses the output (here: the whole table).
func flushRequired() {
	section("7. Flush is required")
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 8, 1, ' ', 0)
	fmt.Fprintln(w, "k\tv\t")
	fmt.Fprintln(w, "key\tvalue\t")
	fmt.Println("bytes before Flush:", sb.Len())
	if err := w.Flush(); err != nil { // Flush returns the underlying write error
		fmt.Println("flush error:", err)
	}
	fmt.Println("bytes after Flush: ", sb.Len())
}

// 8. The Writer buffers until a column block can no longer change:
// a line without any tab-terminated cell lets it emit what it has.
func whenOutputHappens() {
	section("8. when output is emitted")
	var sb strings.Builder
	w := tabwriter.NewWriter(&sb, 0, 8, 1, ' ', 0)
	fmt.Fprintln(w, "a\t1\t")
	fmt.Fprintln(w, "b\t2\t")
	fmt.Println("after 2 tabbed lines:", sb.Len(), "bytes")
	fmt.Fprintln(w, "plain line, no tab")
	fmt.Println("after a plain line:  ", sb.Len(), "bytes")
	fmt.Fprintln(w, "c\t3\t")
	fmt.Println("after next tabbed:   ", sb.Len(), "bytes")
	w.Flush()
	fmt.Println("after Flush:         ", sb.Len(), "bytes")
}

// 9. Width = number of runes. Wide runes, combining marks and ANSI color
// codes break the alignment on a real terminal.
func widthPitfalls() {
	section("9. width is counted in runes")
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 1, ' ', tabwriter.Debug)
	fmt.Fprintln(w, "Go\tascii, 2 runes, 2 columns\t")
	fmt.Fprintln(w, "\uff27\uff4f\tfullwidth, 2 runes, 4 columns\t")
	fmt.Fprintln(w, "cafe\u0301\tcombining accent, 5 runes, 4 columns\t")
	fmt.Fprintln(w, "\x1b[31mred\x1b[0m\tANSI color, 12 runes, 3 columns\t")
	w.Flush()
	fmt.Println("rune counts:", runes("\uff27\uff4f"), runes("cafe\u0301"), runes("\x1b[31mred\x1b[0m"))
}

func runes(s string) int { return len([]rune(s)) }

// 10. Escape (0xff) protects tabs/newlines inside a cell. StripEscape
// removes the 0xff bytes from the output. Width excludes only the 0xff bytes.
func escapedText() {
	section("10. Escape")
	// Escape is a byte constant (0xff). string(tabwriter.Escape) would be the
	// rune U+00FF encoded as 2 bytes ("\xc3\xbf"), which is NOT an escape.
	esc := string([]byte{tabwriter.Escape})
	fmt.Printf("string(rune(Escape)) = %+q, string([]byte{Escape}) = %+q\n", string(rune(tabwriter.Escape)), esc)
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 1, '.', tabwriter.StripEscape|tabwriter.Debug)
	fmt.Fprintln(w, "plain\tcell\t")
	fmt.Fprintln(w, esc+"has\ttab"+esc+"\tcell\t")
	w.Flush()
	var sb strings.Builder
	w = tabwriter.NewWriter(&sb, 0, 8, 1, ' ', 0) // no StripEscape
	fmt.Fprintln(w, esc+"x"+esc+"\ty\t")
	w.Flush()
	fmt.Printf("without StripEscape: %q\n", sb.String())
}
