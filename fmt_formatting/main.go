// Package main demonstrates how the fmt package picks a representation for a
// value: verbs and flags, the Stringer / error / GoStringer / Formatter
// interfaces, method-set surprises, panics inside String, and the
// %!verb(...) error strings fmt prints instead of failing.
package main

import (
	"errors"
	"fmt"
	"strings"
)

// Celsius has a String method on the VALUE receiver, so both Celsius and
// *Celsius satisfy fmt.Stringer.
type Celsius float64

func (c Celsius) String() string { return fmt.Sprintf("%.1f°C", float64(c)) }

// User has String on the POINTER receiver: only *User is a Stringer.
type User struct {
	Name string
	Age  int
}

func (u *User) String() string { return "User(" + u.Name + ")" }

// Status implements both error and Stringer. fmt prefers Error().
type Status int

func (s Status) String() string { return "status-string" }
func (s Status) Error() string  { return "status-error" }

// Token hides its secret in every common verb, and shows a Go-syntax form
// for %#v via GoString.
type Token struct{ Secret string }

func (t Token) String() string   { return "Token(***)" }
func (t Token) GoString() string { return `Token{Secret:"***"}` }

// Point avoids the String() recursion trap by converting to a type
// that has no methods before calling Sprintf.
type Point struct{ X, Y int }

func (p Point) String() string {
	type plain Point // same fields, empty method set
	return fmt.Sprintf("P%v", plain(p))
}

// Node has a pointer-receiver String that dereferences n without a nil check.
type Node struct{ Val int }

func (n *Node) String() string { return fmt.Sprint("Node:", n.Val) }

// Grid's String indexes past the end of its slice and panics.
type Grid struct{ Cells []int }

func (g Grid) String() string { return fmt.Sprint("first=", g.Cells[0]) }

// Money implements fmt.Formatter, so it controls every verb and flag itself.
type Money struct {
	Cents    int64
	Currency string
}

func (m Money) Format(f fmt.State, verb rune) {
	amount := fmt.Sprintf("%d.%02d", m.Cents/100, m.Cents%100)
	switch verb {
	case 'v':
		if f.Flag('+') { // %+v: verbose form
			fmt.Fprintf(f, "Money{Cents:%d Currency:%s}", m.Cents, m.Currency)
			return
		}
		fmt.Fprintf(f, "%s %s", amount, m.Currency)
	case 's':
		s := amount + " " + m.Currency
		if w, ok := f.Width(); ok && len(s) < w {
			pad := strings.Repeat(" ", w-len(s))
			if f.Flag('-') {
				s += pad
			} else {
				s = pad + s
			}
		}
		fmt.Fprint(f, s)
	default:
		// FormatString (Go 1.20) rebuilds the original directive, e.g. "%d".
		fmt.Fprintf(f, "%%!%c(Money=%s)", verb, fmt.FormatString(f, verb))
	}
}

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

func main() {
	section("1. %v family on a struct")
	u := User{Name: "Perry", Age: 30}
	type rawUser struct {
		Name string
		Age  int
	}
	r := rawUser(u)
	fmt.Printf("%%v  %v\n", r)
	fmt.Printf("%%+v %+v\n", r)
	fmt.Printf("%%#v %#v\n", r)
	fmt.Printf("%%T  %T\n", r)

	section("2. Width, precision, flags, argument indexes")
	fmt.Printf("[%8.3f] [%-8d] [%08d] [%+d] [%x] [%X] [%#x]\n", 3.14159, 42, 42, 42, 255, 255, 255)
	fmt.Printf("[%*d] [%.*f]\n", 6, 7, 2, 2.71828)
	fmt.Printf("%[2]s %[1]s %[2]s\n", "world", "hello")
	fmt.Printf("%q %q %+q\n", "tab\t", 'é', "é")
	fmt.Printf("% x | %x\n", "Go!", []byte("Go!"))

	section("3. Stringer and method sets")
	c := Celsius(21.5)
	fmt.Println(c, &c)
	fmt.Println(u)  // value: *User's String is NOT in User's method set
	fmt.Println(&u) // pointer: String is used
	// Formats are held in variables in this file only so that `go vet` stays
	// quiet; with a literal format, vet's printf check reports these lines.
	verbD := "%d\n"
	fmt.Printf(verbD, c) // String is only used for %v %s %q %x %X

	section("4. error beats Stringer, %#v uses GoString")
	fmt.Println(Status(1))
	t := Token{Secret: "hunter2"}
	fmt.Printf("%v | %s | %+v | %#v\n", t, t, t, t)

	section("5. Avoiding String() recursion")
	fmt.Println(Point{1, 2})

	section("6. Panics and nil inside String")
	var n *Node
	fmt.Println(n)
	fmt.Printf("%v\n", n)
	fmt.Println(&Node{Val: 7})
	fmt.Println(Grid{})

	section("7. Formatter takes full control")
	m := Money{Cents: 12345, Currency: "TWD"}
	fmt.Printf("%v\n", m)
	fmt.Printf("%+v\n", m)
	fmt.Printf("[%14s] [%-14s]\n", m, m)
	fmt.Printf(verbD, m)

	section("8. Mistakes are printed, not returned")
	wrongType, missing, trailing := "%d %s\n", "%d %d\n", "100%"
	fmt.Printf(wrongType, "hi", 3)
	fmt.Printf(missing, 1)
	fmt.Printf(verbD, 1, 2) // EXTRA lands AFTER the newline
	fmt.Println()
	fmt.Println(fmt.Sprintf(trailing, nil...))
	fmt.Println(fmt.Sprint(nil), fmt.Sprintf(verbD[:2], nil))

	section("9. Maps are sorted, %w only in Errorf")
	fmt.Println(map[string]int{"b": 2, "c": 3, "a": 1})
	base := errors.New("disk full")
	wrapped := fmt.Errorf("save: %w", base)
	fmt.Println(wrapped, errors.Is(wrapped, base))
	wrapVerb := "save: %w"
	fmt.Println(fmt.Sprintf(wrapVerb, base)) // %w is only valid in Errorf

	section("10. Append variants reuse a buffer")
	buf := make([]byte, 0, 64)
	buf = fmt.Appendf(buf, "id=%d ", 7)
	buf = fmt.Append(buf, "ok", true)
	buf = fmt.Appendln(buf, " done")
	fmt.Print(string(buf))
}
