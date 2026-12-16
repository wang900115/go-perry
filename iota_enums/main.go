// Command iota_enums shows how constants, iota and enum-like types work in Go.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// ---------------------------------------------------------------------------
// 1. iota basics
// ---------------------------------------------------------------------------

// iota is the index of the ConstSpec (line) inside the const block.
const (
	a0 = iota // 0
	a1 = iota // 1
	a2 = iota // 2
)

// A new const block resets iota to 0. Omitting the expression repeats the
// previous one ("implicit repetition"), so b1 and b2 are also "= iota".
const (
	b0 = iota
	b1
	b2
)

// Several names on one line share the same iota; "_" skips a value.
const (
	c0, c1 = iota, iota * 10 // iota = 0
	_, _                     // iota = 1 (skipped, expressions repeated)
	c4, c5                   // iota = 2 -> 2, 20
)

// iota counts lines, not only the ones that use it.
const (
	d0 = "x"  // iota = 0, unused
	d1 = iota // 1
	d2        // 2
)

// ---------------------------------------------------------------------------
// 2. Expressions with iota
// ---------------------------------------------------------------------------

// ByteSize uses the classic Effective Go pattern: skip 0, then KB, MB, ...
type ByteSize float64

const (
	_           = iota // ignore 0
	KB ByteSize = 1 << (10 * iota)
	MB
	GB
	TB
)

func (b ByteSize) String() string {
	switch {
	case b >= TB:
		return fmt.Sprintf("%.2fTB", b/TB)
	case b >= GB:
		return fmt.Sprintf("%.2fGB", b/GB)
	case b >= MB:
		return fmt.Sprintf("%.2fMB", b/MB)
	case b >= KB:
		return fmt.Sprintf("%.2fKB", b/KB)
	}
	return fmt.Sprintf("%.0fB", float64(b))
}

// ---------------------------------------------------------------------------
// 4. A defined enum type with String()
// ---------------------------------------------------------------------------

// Status is an enum. The zero value is reserved for "unknown" so that a
// forgotten field or a zeroed struct is never mistaken for a real state.
type Status uint8

const (
	StatusUnknown   Status = iota // 0: invalid sentinel
	StatusPending                 // 1
	StatusActive                  // 2
	StatusSuspended               // 3
	statusCount                   // 4: unexported, used for range checks
)

var statusNames = [...]string{
	StatusUnknown:   "unknown",
	StatusPending:   "pending",
	StatusActive:    "active",
	StatusSuspended: "suspended",
}

// Compile-time check: this fails to build if a constant is added without a
// name (the array length must equal statusCount).
var _ = [1]struct{}{}[len(statusNames)-int(statusCount)]

func (s Status) String() string {
	if s < statusCount {
		return statusNames[s]
	}
	// Same style as time.Weekday for out-of-range values.
	return fmt.Sprintf("Status(%d)", uint8(s))
}

// IsValid reports whether s is a real state (not unknown, not out of range).
func (s Status) IsValid() bool {
	return s > StatusUnknown && s < statusCount
}

// ---------------------------------------------------------------------------
// 5. Validating values that come from outside
// ---------------------------------------------------------------------------

var ErrInvalidStatus = errors.New("invalid status")

// ParseStatus converts a name to a Status. "unknown" is rejected on purpose.
func ParseStatus(name string) (Status, error) {
	for i := StatusPending; i < statusCount; i++ {
		if statusNames[i] == name {
			return i, nil
		}
	}
	return StatusUnknown, fmt.Errorf("%w: %q", ErrInvalidStatus, name)
}

// StatusFromInt converts a number (e.g. from a database column).
func StatusFromInt(n int) (Status, error) {
	// Check the range on the int first: Status(n) alone would silently
	// truncate 258 to 2 (active).
	if n <= int(StatusUnknown) || n >= int(statusCount) {
		return StatusUnknown, fmt.Errorf("%w: %d", ErrInvalidStatus, n)
	}
	return Status(n), nil
}

// ---------------------------------------------------------------------------
// 6. Bit flags
// ---------------------------------------------------------------------------

// Perm is a set of permissions stored in one integer.
type Perm uint8

const (
	PermRead  Perm = 1 << iota // 1
	PermWrite                  // 2
	PermExec                   // 4
	PermAdmin                  // 8

	PermNone Perm = 0
	PermAll       = PermRead | PermWrite | PermExec | PermAdmin
)

func (p Perm) Has(flag Perm) bool { return p&flag == flag }
func (p Perm) Set(flag Perm) Perm { return p | flag }

// Clear uses &^ (AND NOT), Go's bit-clear operator.
func (p Perm) Clear(flag Perm) Perm  { return p &^ flag }
func (p Perm) Toggle(flag Perm) Perm { return p ^ flag }

var permNames = []struct {
	flag Perm
	name string
}{
	{PermRead, "read"},
	{PermWrite, "write"},
	{PermExec, "exec"},
	{PermAdmin, "admin"},
}

func (p Perm) String() string {
	if p == PermNone {
		return "none"
	}
	var parts []string
	for _, pn := range permNames {
		if p.Has(pn.flag) {
			parts = append(parts, pn.name)
			p = p.Clear(pn.flag)
		}
	}
	if p != 0 { // bits without a name
		parts = append(parts, fmt.Sprintf("0x%x", uint8(p)))
	}
	return strings.Join(parts, "|")
}

// ---------------------------------------------------------------------------
// 7. encoding.TextMarshaler / TextUnmarshaler
// ---------------------------------------------------------------------------

// MarshalText has a value receiver so both Status and *Status implement it.
func (s Status) MarshalText() ([]byte, error) {
	if !s.IsValid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidStatus, uint8(s))
	}
	return []byte(s.String()), nil
}

// UnmarshalText needs a pointer receiver because it modifies s.
func (s *Status) UnmarshalText(text []byte) error {
	v, err := ParseStatus(string(text))
	if err != nil {
		return err
	}
	*s = v
	return nil
}

type Account struct {
	Name   string `json:"name"`
	Status Status `json:"status"`
}

func main() {
	fmt.Println("== 1. iota basics ==")
	fmt.Println("a:", a0, a1, a2)
	fmt.Println("b (new block, implicit repetition):", b0, b1, b2)
	fmt.Println("c (two names per line, _ skips a line):", c0, c1, c4, c5)
	fmt.Println("d (iota counts every line):", d0, d1, d2)

	fmt.Println()
	fmt.Println("== 2. expressions with iota ==")
	fmt.Printf("KB=%.0f MB=%.0f GB=%.0f\n", float64(KB), float64(MB), float64(GB))
	fmt.Println("sizes:", ByteSize(512), ByteSize(1536), 3*GB+512*MB, 2*TB)

	fmt.Println()
	fmt.Println("== 3. untyped vs typed constants ==")
	const huge = 1 << 100 // fine: untyped constants are arbitrary precision
	fmt.Println("huge >> 98 =", huge>>98)
	const third = 1 / 3.0 // untyped float constant
	const intDiv = 1 / 3  // untyped integer constant: integer division
	fmt.Println("1/3.0 =", third, "| 1/3 =", intDiv)
	x := 1 << 10 // untyped constant gets its default type here
	f := 1.5
	fmt.Printf("default types: %T %T %T %T\n", x, f, 'A', 2i)
	var small int8 = 100  // untyped 100 converts implicitly to int8
	var big float64 = 100 // and to float64
	fmt.Println("same untyped 100:", small, big)
	// uint64 is required: math.MaxUint64 overflows int (the default type).
	fmt.Println("uint64(math.MaxUint64) =", uint64(math.MaxUint64))
	// const typed int8 = 200   // compile error: overflows int8
	// fmt.Println(1 << 100)    // compile error: overflows int
	// var d time.Duration = 5; var n int = d // compile error: typed mismatch

	fmt.Println()
	fmt.Println("== 4. enum type with String() ==")
	var zero Status
	fmt.Println("zero value:", zero, "valid:", zero.IsValid())
	var all []string
	for s := StatusPending; s < statusCount; s++ {
		all = append(all, fmt.Sprintf("%d=%v", s, s))
	}
	fmt.Println("all valid:", strings.Join(all, " "))
	rogue := Status(42) // any uint8 converts: Go enums are not closed
	fmt.Printf("Status(42): %v valid: %t\n", rogue, rogue.IsValid())

	fmt.Println()
	fmt.Println("== 5. validating outside input ==")
	for _, in := range []string{"active", "ACTIVE", "unknown", "deleted"} {
		s, err := ParseStatus(in)
		fmt.Printf("ParseStatus(%q) -> %v, err=%v\n", in, s, err)
	}
	for _, n := range []int{3, 0, 7, 258} {
		s, err := StatusFromInt(n)
		fmt.Printf("StatusFromInt(%d) -> %v, err=%v\n", n, s, err)
	}
	n := 258
	fmt.Println("naive Status(n) with n=258:", Status(n), "(silent truncation)")

	fmt.Println()
	fmt.Println("== 6. bit flags ==")
	p := PermRead.Set(PermWrite)
	fmt.Printf("p=%v (%04b) has write: %t has exec: %t\n", p, uint8(p), p.Has(PermWrite), p.Has(PermExec))
	p = p.Clear(PermWrite).Set(PermExec)
	fmt.Printf("clear write, set exec: %v (%04b)\n", p, uint8(p))
	fmt.Printf("toggle admin: %v\n", p.Toggle(PermAdmin))
	fmt.Println("has read|exec:", p.Has(PermRead|PermExec), "has read|write:", p.Has(PermRead|PermWrite))
	fmt.Println("none:", PermNone, "| all:", PermAll, "| unnamed bits:", Perm(0x31))

	fmt.Println()
	fmt.Println("== 7. JSON via TextMarshaler ==")
	out, err := json.Marshal(Account{Name: "perry", Status: StatusActive})
	fmt.Printf("marshal: %s err=%v\n", out, err)

	var acc Account
	err = json.Unmarshal([]byte(`{"name":"ann","status":"suspended"}`), &acc)
	fmt.Printf("unmarshal: %+v err=%v\n", acc, err)

	err = json.Unmarshal([]byte(`{"name":"bob","status":"deleted"}`), &acc)
	fmt.Println("unmarshal bad name: err =", err, "| is ErrInvalidStatus:", errors.Is(err, ErrInvalidStatus))

	err = json.Unmarshal([]byte(`{"name":"eve","status":2}`), &acc)
	fmt.Println("unmarshal number: err =", err)

	_, err = json.Marshal(Account{Name: "zero"})
	fmt.Println("marshal zero value: err =", err)

	byStatus := map[Status]int{StatusActive: 3, StatusPending: 1}
	out, _ = json.Marshal(byStatus)
	fmt.Printf("map keys use MarshalText too: %s\n", out)
}
