// Command const_iota demonstrates Go constants: untyped vs typed constants,
// default types, arbitrary-precision constant arithmetic, iota patterns,
// enum String methods, and the classic pitfalls.
package main

import (
	"fmt"
	"math"
	"time"
)

// 1. iota restarts at 0 in every const block and increments per ConstSpec (line).
type Weekday int

const (
	Sunday  Weekday = iota // 0; the type and expression repeat on the lines below
	Monday                 // 1
	Tuesday                // 2
)

func (d Weekday) String() string {
	switch d {
	case Sunday:
		return "Sunday"
	case Monday:
		return "Monday"
	case Tuesday:
		return "Tuesday"
	}
	return fmt.Sprintf("Weekday(%d)", int(d))
}

// 2. Skipping values with _ and starting from 1 so the zero value means "unknown".
type State int

const (
	StateUnknown State = iota // 0 = zero value, safe default
	StateIdle                 // 1
	_                         // 2 is reserved / skipped
	StateRunning              // 3
)

// 3. Bit flags: 1 << iota.
type Perm uint8

const (
	Read  Perm = 1 << iota // 1
	Write                  // 2
	Exec                   // 4
)

func (p Perm) String() string {
	s := []byte("---")
	if p&Read != 0 {
		s[0] = 'r'
	}
	if p&Write != 0 {
		s[1] = 'w'
	}
	if p&Exec != 0 {
		s[2] = 'x'
	}
	return string(s)
}

// 4. Expressions with iota: byte sizes. KB..YB overflow uint64, but that is fine
// while they stay untyped constants.
const (
	_  = iota
	KB = 1 << (10 * iota)
	MB
	GB
	TB
	PB
	EB
	ZB // 1 << 70: does not fit in any integer type
	YB // 1 << 80
)

// 5. iota counts lines, not names: two constants on one line share the same iota.
const (
	A, B = iota, iota * 10 // 0, 0
	C, D                   // 1, 10
	E, F                   // 2, 20
)

// 6. iota is the index of the line inside the block, even if earlier lines do not use it.
const (
	X = "x"  // iota 0, unused
	Y = iota // 1
	Z        // 2
)

func main() {
	fmt.Println("== 1. iota enums with String ==")
	fmt.Println(Sunday, Monday, Tuesday, Weekday(7))
	fmt.Printf("%v %d\n", Tuesday, Tuesday)

	fmt.Println("\n== 2. skip with _ and zero value ==")
	var s State
	fmt.Println("zero value:", s, "== StateUnknown:", s == StateUnknown, "StateRunning:", StateRunning)

	fmt.Println("\n== 3. bit flags ==")
	p := Read | Exec
	fmt.Println(Read, Write, Exec, p, uint8(p))
	p |= Write
	p &^= Exec // AND NOT clears a bit
	fmt.Println("after |= Write, &^= Exec:", p)

	fmt.Println("\n== 4. untyped constants are exact (arbitrary precision) ==")
	fmt.Println("KB MB GB:", KB, MB, GB)
	fmt.Println("YB / ZB =", YB/ZB) // 1<<10; the intermediates never needed to fit in uint64
	// fmt.Println(YB)              // compile error: cannot use YB (untyped int constant 1208925819614629174706176) as int value in argument to fmt.Println (overflows)
	const huge = 1 << 100
	fmt.Println("huge >> 98 =", huge>>98)
	const big = 1e300
	fmt.Println("big*big/big constant:", big*big/big) // exact: the 1e600 intermediate is fine
	v := 1e300
	fmt.Println("v*v/v float64 run time:", v*v/v) // v*v overflows to +Inf first
	x := 0.1
	fmt.Println("0.1+0.2 constant:", 0.1+0.2, "| run time:", x+0.2)

	fmt.Println("\n== 5. default types of untyped constants ==")
	a := 1     // untyped int    -> int
	b := 1.0   // untyped float  -> float64
	c := 'x'   // untyped rune   -> rune (int32)
	d := 1i    // untyped complex -> complex128
	e := "hi"  // untyped string -> string
	f := 1 > 0 // untyped bool   -> bool
	fmt.Printf("%T %T %T %T %T %T\n", a, b, c, d, e, f)
	var any1 interface{} = 1 << 10 // converted to its default type int
	fmt.Printf("interface holds %T\n", any1)

	fmt.Println("\n== 6. untyped mixes freely, typed does not ==")
	const untypedTimeout = 5
	const typedTimeout int = 5
	fmt.Println(untypedTimeout * time.Second) // untyped 5 becomes time.Duration
	// fmt.Println(typedTimeout * time.Second) // compile error: invalid operation: mismatched types int and time.Duration
	fmt.Println(time.Duration(typedTimeout) * time.Second)
	var f32 float32 = untypedTimeout // untyped int constant fits float32: OK
	var u8 uint8 = 255               // OK
	// var u8b uint8 = 256           // compile error: cannot use 256 (untyped int constant) as uint8 value in variable declaration (overflows)
	// fmt.Println(math.MaxUint64)  // compile error: cannot use math.MaxUint64 (untyped int constant 18446744073709551615) as int value in argument to fmt.Println (overflows)
	fmt.Println(f32, u8, math.MaxInt64, uint64(math.MaxUint64))

	fmt.Println("\n== 7. iota counts lines ==")
	fmt.Println("A B C D E F:", A, B, C, D, E, F)
	fmt.Println("X Y Z:", X, Y, Z)

	fmt.Println("\n== 8. pitfall: constant vs variable shift ==")
	n := 63
	fmt.Println("1<<62 constant:", 1<<62)
	fmt.Println("1<<n with n=63 at run time wraps (int):", 1<<n)
	// The untyped 1 in a non-constant shift takes the type the context wants:
	// var g float64 = 1 << n // compile error: invalid operation: shifted operand 1 (type float64) must be integer
	// var h = float64(1 << n)   // same error: a conversion is also such a context
	var g = float64(int(1) << n) // OK: give the operand a type first
	fmt.Println("float64(1<<n):", g)
	fmt.Println("integer division of constants: 3/2 =", 3/2, "| 3.0/2 =", 3.0/2)
}
