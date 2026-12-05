// Package main demonstrates encoding/csv: RFC 4180 quoting, streaming with
// Read and io.EOF, FieldsPerRecord and ErrFieldCount (which still returns the
// record), *ParseError positions, LazyQuotes, ReuseRecord aliasing, the UTF-8
// BOM that Excel adds, and the buffered Writer (Flush/Error, UseCRLF).
package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

func main() {
	quoting()
	streaming()
	fieldCount()
	parseErrors()
	reuseRecord()
	bom()
	writer()
}

// 1. Quoted fields may contain commas, doubled quotes and newlines.
// CRLF line endings become plain \n, even inside quoted fields.
func quoting() {
	fmt.Println("== 1. RFC 4180 quoting ==")
	in := "name,note\r\n" +
		"perry,\"likes Go, a lot\"\r\n" +
		"\"o\"\"neil\",\"line1\r\nline2\"\r\n" +
		"\r\n" + // blank lines are skipped
		"  spaced  ,kept\r\n" // spaces are part of the field
	records, err := csv.NewReader(strings.NewReader(in)).ReadAll()
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	for _, rec := range records {
		fmt.Printf("%d fields: %q\n", len(rec), rec)
	}
}

// 2. Read one record at a time; io.EOF ends the loop. FieldPos reports where
// a field started, which is useful for error messages.
func streaming() {
	fmt.Println("\n== 2. streaming with Read ==")
	in := "# exported 2026-12-05\nid;amount\n1;  10\n2;  25\n"
	r := csv.NewReader(strings.NewReader(in))
	r.Comma = ';'
	r.Comment = '#'
	r.TrimLeadingSpace = true
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println("error:", err)
			return
		}
		line, col := r.FieldPos(1)
		fmt.Printf("%q (field 1 at line %d col %d, offset now %d)\n", rec, line, col, r.InputOffset())
	}
}

// 3. FieldsPerRecord: 0 locks the count to the first record. On a mismatch
// Read returns the record AND ErrFieldCount, so a "skip on error" loop that
// still uses rec must check for it explicitly.
func fieldCount() {
	fmt.Println("\n== 3. FieldsPerRecord and ErrFieldCount ==")
	in := "a,b,c\n1,2,3\n4,5\n6,7,8\n"
	r := csv.NewReader(strings.NewReader(in))
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if errors.Is(err, csv.ErrFieldCount) {
			fmt.Printf("bad row %q: %v\n", rec, err)
			continue // Read can continue after ErrFieldCount
		}
		if err != nil {
			fmt.Println("fatal:", err)
			return
		}
		fmt.Printf("ok  row %q\n", rec)
	}

	r = csv.NewReader(strings.NewReader(in))
	r.FieldsPerRecord = -1 // variable number of fields
	all, err := r.ReadAll()
	fmt.Println("FieldsPerRecord=-1:", len(all), "records, err =", err)
}

// 4. Malformed quotes produce a *csv.ParseError with line and column.
// LazyQuotes accepts some of them instead.
func parseErrors() {
	fmt.Println("\n== 4. ParseError and LazyQuotes ==")
	inputs := []string{
		"id,title\n1,a \"quoted\" word\n", // bare quote in an unquoted field
		"id,title\n1,\"unterminated\n",    // quote never closed
	}
	for _, in := range inputs {
		_, err := csv.NewReader(strings.NewReader(in)).ReadAll()
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			fmt.Printf("strict: line %d col %d: %v (ErrBareQuote=%t ErrQuote=%t)\n",
				pe.Line, pe.Column, pe.Err,
				errors.Is(err, csv.ErrBareQuote), errors.Is(err, csv.ErrQuote))
		}
		lazy := csv.NewReader(strings.NewReader(in))
		lazy.LazyQuotes = true
		recs, err := lazy.ReadAll()
		fmt.Printf("lazy:   %q err=%v\n", recs, err)
	}
}

// 5. ReuseRecord: Read may return a slice that shares its backing array with
// the previous call. Keeping the slice without copying it is a bug.
func reuseRecord() {
	fmt.Println("\n== 5. ReuseRecord aliasing ==")
	in := "x,1\ny,2\nz,3\n"
	for _, reuse := range []bool{false, true} {
		r := csv.NewReader(strings.NewReader(in))
		r.ReuseRecord = reuse
		var kept [][]string
		for {
			rec, err := r.Read()
			if err != nil {
				break
			}
			kept = append(kept, rec) // no copy
		}
		fmt.Printf("ReuseRecord=%-5t kept: %q\n", reuse, kept)
	}
}

// 6. Files saved by Excel as "CSV UTF-8" start with a BOM (EF BB BF).
// encoding/csv does not strip it, so the first header name is wrong.
func bom() {
	fmt.Println("\n== 6. UTF-8 BOM ==")
	data := []byte("\xEF\xBB\xBFid,name\n1,perry\n")
	header, _ := csv.NewReader(bytes.NewReader(data)).Read()
	fmt.Printf("raw header[0] = %q, equals \"id\": %t\n", header[0], header[0] == "id")

	trimmed := bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	header, _ = csv.NewReader(bytes.NewReader(trimmed)).Read()
	fmt.Printf("trimmed header[0] = %q, equals \"id\": %t\n", header[0], header[0] == "id")
}

// 7. Writer quotes only when needed and buffers output: call Flush, then
// check Error. UseCRLF gives \r\n line endings.
func writer() {
	fmt.Println("\n== 7. Writer ==")
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	rows := [][]string{
		{"id", "comment"},
		{"1", "plain"},
		{"2", "has, comma"},
		{"3", `say "hi"`},
		{"4", "two\nlines"},
		{"5", " leading space"},
		{"6", ""},
	}
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			fmt.Println("write:", err)
			return
		}
	}
	fmt.Println("bytes before Flush:", buf.Len())
	w.Flush()
	if err := w.Error(); err != nil {
		fmt.Println("flush:", err)
		return
	}
	fmt.Print(buf.String())

	buf.Reset()
	w = csv.NewWriter(&buf)
	w.UseCRLF = true
	_ = w.WriteAll([][]string{{"a", "b"}, {"c", "d"}}) // WriteAll calls Flush
	fmt.Printf("UseCRLF: %q\n", buf.String())
}
