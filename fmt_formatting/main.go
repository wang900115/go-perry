// Package main demonstrates how the fmt package chooses what to print:
// verbs and flags, the Stringer/GoStringer/Formatter/error interfaces,
// method-set pitfalls, recursion in String, and fmt's error strings.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Point struct {
	X, Y int
}

// Level has a String method on the VALUE receiver: works for Level and *Level.
type Level int

func (l Level) String() string {
	switch l {
	case 0:
		return "DEBUG"
	case 1:
		return "INFO"
	default:
		return fmt.Sprintf("Level(%d)", int(l)) // convert to int: no recursion
	}
}

// User has String on the POINTER receiver: a plain User value does not have it.
type User struct {
	Name  string
	email string
}

func (u *User) String() string { return "User<" + u.Name + ">" }

// Temp shows the classic infinite-recursion trap and its fix.
type Temp float64

func (t Temp) String() string {
	// return fmt.Sprintf("%v°C", t) // BUG: %v calls t.String() again -> stack overflow
	return fmt.Sprintf("%.1f°C", float64(t)) // fix: format the underlying type
}

// Secret implements GoStringer so %#v does not leak the value.
type Secret string

func (Secret) String() string   { return "******" }
func (Secret) GoString() string { return `Secret("******")` }

// Money implements fmt.Formatter: full control over every verb and flag.
type Money struct {
	Cents    int64
	Currency string
}

func (m Money) Format(f fmt.State, verb rune) {
	switch verb {
	case 'v', 's':
		s := fmt.Sprintf("%d.%02d", m.Cents/100, m.Cents%100)
		if f.Flag('+') {
			s = m.Currency + " " + s
		}
		if w, ok := f.Width(); ok && len(s) < w {
			pad := strings.Repeat(" ", w-len(s))
			if f.Flag('-') {
				s += pad
			} else {
				s = pad + s
			}
		}
		fmt.Fprint(f, s)
	case 'd':
		fmt.Fprintf(f, "%d", m.Cents)
	default:
		// Mimic fmt's own bad-verb notation.
		fmt.Fprintf(f, "%%!%c(Money=%d)", verb, m.Cents)
	}
}

// NotFound is both an error and a Stringer: Error() wins.
type NotFound struct{ Key string }

func (e NotFound) Error() string  { return "not found: " + e.Key }
func (e NotFound) String() string { return "NotFound{" + e.Key + "}" }

// Node has a String method that dereferences the receiver.
type Node struct{ Val int }

func (n *Node) String() string { return fmt.Sprintf("Node(%d)", n.Val) }

func section(title string) { fmt.Printf("\n== %s ==\n", title) }

func main() {
	section("1. %v, %+v, %#v, %T")
	p := Point{1, 2}
	fmt.Printf("%v | %+v | %#v | %T\n", p, p, p, p)
	fmt.Printf("%v | %+v\n", &p, &p) // pointer to struct prints &{...}
	m := map[string]int{"b": 2, "a": 1, "c": 3}
	fmt.Printf("%v (map keys are printed sorted)\n", m)
	var np *Point
	var ns []int
	fmt.Printf("%v %v %#v %d\n", np, ns, ns, len(ns))

	section("2. Stringer and method sets")
	fmt.Println(Level(1), Level(7))
	lv := Level(0)
	fmt.Println(&lv) // *Level also has the value method
	u := User{Name: "perry", email: "hidden"}
	// Value: String is not in User's method set -> raw struct,
	// including the unexported field.
	fmt.Println(u)
	// Pointer: *User has String, so it is called.
	fmt.Println(&u)
	// String is used only for verbs valid for strings (%v %s %q %x %X); %d skips it.
	fmt.Printf("%d %s %q %x\n", Level(1), Level(1), Level(1), Level(1))

	section("3. Recursion trap")
	fmt.Println(Temp(36.57))

	section("4. GoStringer and Formatter")
	s := Secret("hunter2")
	fmt.Printf("%v | %s | %#v\n", s, s, s)
	price := Money{Cents: 12345, Currency: "TWD"}
	fmt.Printf("[%v] [%+v] [%10v] [%-10v] [%d] [%x]\n", price, price, price, price, price, price)

	section("5. Priority: Formatter > error > Stringer")
	err := NotFound{"user:42"}
	fmt.Println(err)
	fmt.Printf("%v | %s\n", err, err)
	wrapped := fmt.Errorf("load profile: %w", err)
	var nf NotFound
	fmt.Println(wrapped, "| errors.As:", errors.As(wrapped, &nf))

	section("6. Width, precision, flags, argument index")
	fmt.Printf("[%5d] [%-5d] [%05d] [%+d] [%x] [%#x] [%o] [%b]\n", 42, 42, 42, 42, 255, 255, 8, 5)
	fmt.Printf("[%8.3f] [%-8.2f] [%e] [%g] [%g]\n", 3.14159, 2.5, 123456.789, 0.000012, 100000000.0)
	fmt.Printf("[%10s] [%-10s] [%.3s] [%q] [% x] [%U]\n", "go", "go", "golang", "tab\t", "Go", '世')
	fmt.Printf("[%*d] [%-*d]\n", 6, 7, 6, 7) // width taken from the argument list
	fmt.Printf("%[2]s %[1]s %[2]s\n", "world", "hello")
	fmt.Printf("%d %[1]x %[1]o %#[1]b\n", 10)

	section("7. Mistakes become text, not panics")
	// go vet reports all of these at build time. The formats live in a slice
	// here only so that vet stays quiet and we can see the runtime output.
	bad := []struct {
		format string
		args   []any
	}{
		{"%d", []any{"hi"}}, // wrong type
		{"%d %d", []any{1}}, // missing argument
		{"%d", []any{1, 2}}, // extra argument
		{"%z", []any{3}},    // unknown verb
		{"%", nil},          // verb missing at the end
	}
	for _, b := range bad {
		fmt.Printf("%-8q-> ", b.format)
		fmt.Printf(b.format, b.args...)
		fmt.Println()
	}
	var nilNode *Node
	fmt.Println(nilNode) // nil pointer receiver panics -> fmt prints <nil>
	fmt.Printf("%v\n", []*Node{{1}, nil})

	section("8. Print vs Println spacing, Sprint/Fprint/Append")
	fmt.Print("a", "b", 1, 2, "c", "\n") // space only between two non-strings
	fmt.Println("a", "b", 1, 2, "c")     // always spaces
	buf := fmt.Appendf(nil, "id=%d", 7)  // Go 1.19+: append to a []byte
	buf = fmt.Append(buf, " ok")
	fmt.Fprintln(os.Stdout, string(buf), len(buf))
}
