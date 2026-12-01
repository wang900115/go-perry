// Package main demonstrates strconv: converting between strings and numbers,
// bools and quoted strings, and how its errors and edge cases behave.
package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"testing"
)

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

// show prints a parse result and classifies the error.
func show(label string, v any, err error) {
	switch {
	case err == nil:
		fmt.Printf("%-30s -> %v\n", label, v)
	case errors.Is(err, strconv.ErrRange):
		fmt.Printf("%-30s -> %v  (ErrRange: %v)\n", label, v, err)
	case errors.Is(err, strconv.ErrSyntax):
		fmt.Printf("%-30s -> %v  (ErrSyntax: %v)\n", label, v, err)
	default:
		fmt.Printf("%-30s -> %v  (other: %v)\n", label, v, err)
	}
}

func main() {
	section("1. Atoi and ParseInt(s, base, bitSize)")
	n, err := strconv.Atoi("08")
	show(`Atoi("08")`, n, err)
	n, err = strconv.Atoi(" 42")
	show(`Atoi(" 42")`, n, err)
	n, err = strconv.Atoi("+42")
	show(`Atoi("+42")`, n, err)
	i64, err := strconv.ParseInt("ff", 16, 64)
	show(`ParseInt("ff", 16, 64)`, i64, err)
	i64, err = strconv.ParseInt("0x1F", 0, 64)
	show(`ParseInt("0x1F", 0, 64)`, i64, err)
	i64, err = strconv.ParseInt("0x1F", 16, 64)
	show(`ParseInt("0x1F", 16, 64)`, i64, err)
	i64, err = strconv.ParseInt("0o17", 0, 64)
	show(`ParseInt("0o17", 0, 64)`, i64, err)
	i64, err = strconv.ParseInt("017", 0, 64)
	show(`ParseInt("017", 0, 64)`, i64, err)
	i64, err = strconv.ParseInt("1_000_000", 0, 64)
	show(`ParseInt("1_000_000", 0, 64)`, i64, err)
	i64, err = strconv.ParseInt("1_000_000", 10, 64)
	show(`ParseInt("1_000_000", 10, 64)`, i64, err)

	section("2. bitSize: out of range returns the CLAMPED value + ErrRange")
	i64, err = strconv.ParseInt("200", 10, 8)
	show(`ParseInt("200", 10, 8)`, i64, err)
	i64, err = strconv.ParseInt("-200", 10, 8)
	show(`ParseInt("-200", 10, 8)`, i64, err)
	u64, err := strconv.ParseUint("-1", 10, 64)
	show(`ParseUint("-1", 10, 64)`, u64, err)
	u64, err = strconv.ParseUint("300", 10, 8)
	show(`ParseUint("300", 10, 8)`, u64, err)
	// Convert only after checking err; the result type is always int64/uint64.
	if v, err := strconv.ParseInt("120", 10, 8); err == nil {
		b := int8(v)
		fmt.Printf("int8 after a checked parse: %d (%T)\n", b, b)
	}
	fmt.Println("strconv.IntSize =", strconv.IntSize, "(Atoi == ParseInt(s, 10, 0))")

	section("3. *strconv.NumError")
	_, err = strconv.ParseInt("12a", 10, 64)
	var ne *strconv.NumError
	if errors.As(err, &ne) {
		fmt.Printf("Func=%s Num=%q Err=%v\n", ne.Func, ne.Num, ne.Err)
	}
	fmt.Println("full message:", err)

	section("4. ParseFloat")
	for _, s := range []string{"3.14", "1e3", ".5", "inf", "-Inf", "NaN", "0x1p-2", "1_000.5", "1e400", "1e-400", "3.14abc"} {
		f, err := strconv.ParseFloat(s, 64)
		show(fmt.Sprintf("ParseFloat(%q, 64)", s), f, err)
	}
	f32, _ := strconv.ParseFloat("0.1", 32)
	fmt.Printf("ParseFloat(\"0.1\", 32) is float64 %v, exact as float32 %v\n", f32, float32(f32))

	section("5. FormatFloat: format, precision, bitSize")
	c := 0.1 + 0.2 // constant expression: computed exactly at compile time
	a, b := 0.1, 0.2
	x := a + b // run-time float64 addition
	fmt.Println(strconv.FormatFloat(c, 'f', -1, 64), "(constant 0.1 + 0.2)")
	fmt.Println(strconv.FormatFloat(x, 'f', -1, 64)) // shortest string that round-trips
	fmt.Println(strconv.FormatFloat(x, 'f', 2, 64))
	fmt.Println(strconv.FormatFloat(x, 'e', 3, 64))
	fmt.Println(strconv.FormatFloat(1234567.0, 'g', -1, 64))
	fmt.Println(strconv.FormatFloat(1e21, 'g', -1, 64), strconv.FormatFloat(1e21, 'f', -1, 64))
	fmt.Println(strconv.FormatFloat(2.5, 'f', 0, 64), strconv.FormatFloat(3.5, 'f', 0, 64), "(round half to even)")
	var g float32 = 0.1
	fmt.Println(strconv.FormatFloat(float64(g), 'f', -1, 64), "vs", strconv.FormatFloat(float64(g), 'f', -1, 32))
	back, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'g', -1, 64), 64)
	fmt.Println("round-trip exact:", back == x)
	fmt.Println(strconv.FormatFloat(math.Inf(1), 'f', -1, 64), strconv.FormatFloat(math.NaN(), 'f', -1, 64))

	section("6. FormatInt / ParseBool")
	fmt.Println(strconv.FormatInt(-255, 16), strconv.FormatInt(255, 2), strconv.FormatInt(35, 36), strconv.FormatUint(math.MaxUint64, 10))
	for _, s := range []string{"1", "t", "TRUE", "True", "tRuE", "yes", "0", "F"} {
		b, err := strconv.ParseBool(s)
		show(fmt.Sprintf("ParseBool(%q)", s), b, err)
	}

	section("7. Quote / Unquote")
	fmt.Println(strconv.Quote("tab\there \"quoted\" 世界\x00"))
	fmt.Println(strconv.QuoteToASCII("世界"))
	fmt.Println(strconv.QuoteRune('☺'), strconv.Quote("\xff"))
	for _, s := range []string{`"a\tb"`, "`raw\\n`", `'x'`, `'xy'`, `abc`, `"unterminated`} {
		u, err := strconv.Unquote(s)
		show(fmt.Sprintf("Unquote(%s)", s), fmt.Sprintf("%q", u), err)
	}

	section("8. Allocations: Append*, Itoa, fmt.Sprint")
	buf := make([]byte, 0, 64)
	report := func(name string, f func()) {
		fmt.Printf("%-24s %.0f allocs/op\n", name, testing.AllocsPerRun(1000, f))
	}
	var sink string
	report("AppendInt(buf[:0], 12345)", func() { buf = strconv.AppendInt(buf[:0], 12345, 10) })
	report("Itoa(42)", func() { sink = strconv.Itoa(42) })
	report("Itoa(12345)", func() { sink = strconv.Itoa(12345) })
	report("fmt.Sprint(12345)", func() { sink = fmt.Sprint(12345) })
	_ = sink
	buf = strconv.AppendQuote(append(buf[:0], "name="...), "perry")
	buf = strconv.AppendBool(append(buf, " ok="...), true)
	fmt.Println(string(buf))
}
