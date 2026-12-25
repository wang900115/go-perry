// Arbitrary-precision arithmetic with math/big: big.Int, big.Rat and big.Float.
package main

import (
	"fmt"
	"math"
	"math/big"
	"testing"
)

func main() {
	overflow()
	receiverAPI()
	shallowCopy()
	compare()
	division()
	parsing()
	rationals()
	floats()
	modExp()
}

// 1. Fixed-size integers wrap around silently; big.Int grows as needed.
func overflow() {
	fmt.Println("== 1. overflow")
	var i int64 = math.MaxInt64
	i++
	fmt.Println("int64 MaxInt64+1 =", i)

	var u uint64 = 1
	for k := uint64(1); k <= 25; k++ {
		u *= k
	}
	fmt.Println("uint64 25!       =", u, "(wrong, wrapped)")

	f := big.NewInt(1)
	for k := int64(1); k <= 25; k++ {
		f.Mul(f, big.NewInt(k))
	}
	fmt.Println("big.Int 25!      =", f)
	fmt.Println("bits needed      =", f.BitLen())
	fmt.Println("MulRange(1, 25)  =", new(big.Int).MulRange(1, 25))
}

// 2. z.Op(x, y) stores the result in z AND returns z.
func receiverAPI() {
	fmt.Println("\n== 2. receiver is the destination")
	a := big.NewInt(10)
	b := big.NewInt(3)

	var z big.Int // the zero value is a usable 0
	z.Add(a, b)
	fmt.Println("z.Add(a, b) ->", &z, "| a, b unchanged:", a, b)

	// Chaining works because every method returns its receiver: (a*b) + 7
	r := new(big.Int).Mul(a, b)
	r.Add(r, big.NewInt(7)) // aliasing the receiver with an operand is allowed
	fmt.Println("(a*b)+7       ->", r)

	// Trap: using an operand as the receiver overwrites it.
	c := big.NewInt(10)
	sum := c.Add(c, b) // c is now 13, and sum == c (same pointer)
	fmt.Println("c.Add(c, b)   -> c =", c, "| sum == c:", sum == c)

	// Reusing one result Int avoids allocating a new one per step.
	x := new(big.Int).Lsh(big.NewInt(1), 512)
	acc := new(big.Int)
	fresh := testing.AllocsPerRun(100, func() {
		_ = new(big.Int).Mul(x, x)
	})
	reused := testing.AllocsPerRun(100, func() {
		acc.Mul(x, x)
	})
	fmt.Printf("allocs/op: new(big.Int).Mul = %.0f, acc.Mul (reused) = %.0f\n", fresh, reused)
}

// 3. A big.Int holds a slice of words: copying the struct shares that slice.
func shallowCopy() {
	fmt.Println("\n== 3. shallow copy vs Set")
	a := new(big.Int).Lsh(big.NewInt(1), 100)
	a.Add(a, big.NewInt(5)) // 2^100 + 5

	shallow := *a // copies sign + slice header, NOT the digits (go vet does not catch this)
	deep := new(big.Int).Set(a)

	a.Add(a, big.NewInt(1)) // in place: same backing array is reused
	fmt.Println("a       =", a)
	fmt.Println("shallow =", &shallow, "<- changed too, shares a's words")
	fmt.Println("deep    =", deep, "<- independent copy")
}

// 4. Compare values with Cmp/Sign, never with == on pointers.
func compare() {
	fmt.Println("\n== 4. comparing")
	p := big.NewInt(42)
	q := big.NewInt(42)
	fmt.Println("p == q    :", p == q, "(pointer comparison)")
	fmt.Println("p.Cmp(q)  :", p.Cmp(q))
	fmt.Println("Sign(-7)  :", big.NewInt(-7).Sign())

	// As a map key, use the decimal string (or Bytes for non-negative values).
	seen := map[string]bool{p.String(): true}
	fmt.Println("seen[q]   :", seen[q.String()])
}

// 5. Quo/Rem truncate like Go's / and %; Div/Mod are Euclidean.
func division() {
	fmt.Println("\n== 5. Quo/Rem vs Div/Mod")
	x, y := big.NewInt(-7), big.NewInt(2)
	q, r := new(big.Int).QuoRem(x, y, new(big.Int))
	d, m := new(big.Int).DivMod(x, y, new(big.Int))
	fmt.Printf("Go: -7/2 = %d, -7%%2 = %d\n", -7/2, -7%2)
	fmt.Printf("QuoRem   = %v, %v  (truncated)\n", q, r)
	fmt.Printf("DivMod   = %v, %v  (Euclidean, m >= 0)\n", d, m)

	defer func() { fmt.Println("divide by zero -> panic:", recover()) }()
	new(big.Int).Quo(x, new(big.Int))
}

// 6. SetString reports failure with ok == false; the receiver is then undefined.
func parsing() {
	fmt.Println("\n== 6. SetString")
	n, ok := new(big.Int).SetString("123456789012345678901234567890", 10)
	fmt.Println("base 10 :", n, ok)
	n, ok = new(big.Int).SetString("0xff_ff", 0) // base 0: prefix decides, _ allowed
	fmt.Println("base 0  :", n, ok)
	n, ok = new(big.Int).SetString("0xff_ff", 16)
	fmt.Println("base 16 :", n, ok, "(prefix and _ only valid with base 0)")
	n, ok = new(big.Int).SetString("12abc", 10)
	fmt.Println("bad     :", n, ok)
	fmt.Println("Text(2) :", big.NewInt(10).Text(2), "| Text(36):", big.NewInt(1295).Text(36))
}

// 7. big.Rat is exact: good for money and ratios.
func rationals() {
	fmt.Println("\n== 7. big.Rat (exact fractions)")
	x, y := 0.1, 0.2
	fmt.Println("const   0.1+0.2       =", 0.1+0.2, "(untyped constants are exact at compile time)")
	fmt.Println("float64 x+y           =", x+y)
	a, _ := new(big.Rat).SetString("0.1")
	b, _ := new(big.Rat).SetString("0.2")
	s := new(big.Rat).Add(a, b)
	fmt.Println("Rat     0.1+0.2       =", s, "=", s.FloatString(2))

	fmt.Println("NewRat(6, 4)          =", big.NewRat(6, 4), "(normalized)")

	// SetFloat64 keeps the exact binary value of the float64.
	fmt.Println("SetFloat64(0.1)       =", new(big.Rat).SetFloat64(0.1))

	// 1000.00 at 3.5% per year, compounded monthly for 12 months.
	balance, _ := new(big.Rat).SetString("1000")
	rate := big.NewRat(35, 1000*12) // 0.035 / 12
	factor := new(big.Rat).Add(big.NewRat(1, 1), rate)
	for range 12 {
		balance.Mul(balance, factor)
	}
	fmt.Println("compound, exact denom =", balance.Denom().BitLen(), "bits")
	fmt.Println("compound, to cents    =", balance.FloatString(2))
	fmt.Println("FloatString(0) of 5/2 =", big.NewRat(5, 2).FloatString(0), "(half away from zero)")
}

// 8. big.Float has a precision in BITS (mantissa), not decimal digits.
func floats() {
	fmt.Println("\n== 8. big.Float precision")
	f := big.NewFloat(0.1) // prec 53: already the rounded binary 0.1
	fmt.Println("NewFloat(0.1) prec  =", f.Prec())
	fmt.Println("NewFloat(0.1) 30dp  =", f.Text('f', 30))

	g, _, _ := big.ParseFloat("0.1", 10, 200, big.ToNearestEven)
	fmt.Println("Parse 0.1 @200 bits =", g.Text('f', 30))

	// The zero value has prec 0 and adopts the max precision of the operands.
	var z big.Float
	z.Add(f, g)
	fmt.Println("zero value adopts   =", z.Prec(), "bits")

	// Every operation rounds to the receiver's precision and reports accuracy.
	third := new(big.Float).SetPrec(20).Quo(big.NewFloat(1), big.NewFloat(3))
	fmt.Println("1/3 @20 bits        =", third.Text('g', 10), third.Acc())

	sqrt2 := new(big.Float).SetPrec(200).SetInt64(2)
	sqrt2.Sqrt(sqrt2)
	fmt.Println("sqrt(2) @200 bits   =", sqrt2.Text('f', 50))
}

// 9. Modular exponentiation: the core of RSA and Diffie-Hellman.
func modExp() {
	fmt.Println("\n== 9. Exp and ProbablyPrime")
	m := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 127), big.NewInt(1)) // 2^127-1
	fmt.Println("2^127-1 prime?   =", m.ProbablyPrime(20))
	// Fermat: a^(p-1) mod p == 1 for prime p.
	e := new(big.Int).Sub(m, big.NewInt(1))
	fmt.Println("3^(p-1) mod p    =", new(big.Int).Exp(big.NewInt(3), e, m))
	fmt.Println("2^1000 digits    =", len(new(big.Int).Exp(big.NewInt(2), big.NewInt(1000), nil).String()))
}
