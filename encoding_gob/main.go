// Package main demonstrates encoding/gob: Go's self-describing binary
// format for Go-to-Go communication (RPC, caches, snapshots, deep copies).
package main

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"io"
	"strings"
)

// ---------- 1. Basic round trip ----------

type Address struct {
	City string
	Zip  string
}

type User struct {
	ID      int
	Name    string
	Tags    []string
	Home    *Address // pointers are followed; the pointer itself is not sent
	Scores  map[string]int
	private string // unexported: silently ignored
}

func basicRoundTrip() {
	fmt.Println("== 1. basic round trip ==")
	in := User{
		ID: 7, Name: "Perry", Tags: []string{"go", "gob"},
		Home:    &Address{City: "Taipei", Zip: "100"},
		Scores:  map[string]int{"math": 90},
		private: "secret",
	}

	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(in); err != nil {
		panic(err)
	}
	fmt.Println("encoded bytes:", buf.Len())

	var out User
	if err := gob.NewDecoder(&buf).Decode(&out); err != nil {
		panic(err)
	}
	fmt.Printf("decoded: ID=%d Name=%s Tags=%v Home=%+v Scores=%v private=%q\n",
		out.ID, out.Name, out.Tags, *out.Home, out.Scores, out.private)
}

// ---------- 2. Type info is sent once per stream ----------

type Point struct{ X, Y int }

func typeInfoOncePerStream() {
	fmt.Println("\n== 2. type info is sent once per Encoder ==")
	var buf bytes.Buffer
	enc := gob.NewEncoder(&buf)
	for i := 1; i <= 3; i++ {
		before := buf.Len()
		_ = enc.Encode(Point{X: i, Y: i * 10})
		fmt.Printf("message %d: %d bytes\n", i, buf.Len()-before)
	}

	// One Decoder must read the whole stream: it remembers the type
	// definitions from the first message.
	dec := gob.NewDecoder(&buf)
	for {
		var p Point
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			panic(err)
		}
		fmt.Printf("%+v ", p)
	}
	fmt.Println()

	// A fresh Encoder per message re-sends the type every time.
	var buf2 bytes.Buffer
	for i := 1; i <= 3; i++ {
		_ = gob.NewEncoder(&buf2).Encode(Point{X: i, Y: i * 10})
	}
	fmt.Println("3 messages with a new Encoder each:", buf2.Len(), "bytes")

	// A fresh Decoder in the middle of a stream has no type definitions.
	var buf3 bytes.Buffer
	enc3 := gob.NewEncoder(&buf3)
	_ = enc3.Encode(Point{1, 2})
	_ = enc3.Encode(Point{3, 4})
	var first Point
	// bytes.Buffer is an io.ByteReader, so this Decoder reads exactly one
	// message. With a plain io.Reader the Decoder wraps it in a bufio.Reader
	// and may consume bytes beyond the first message.
	_ = gob.NewDecoder(&buf3).Decode(&first)
	var second Point
	err := gob.NewDecoder(&buf3).Decode(&second)
	fmt.Println("new Decoder mid-stream:", err)
}

// ---------- 3. Schema evolution: fields matched by name ----------

type UserV1 struct {
	ID    int
	Name  string
	Email string
}

type UserV2 struct {
	ID       int64  // int -> int64: allowed (all signed ints are one wire type)
	Name     string // kept
	Nickname string // new field: stays zero
	// Email removed: ignored on decode
}

type UserBadType struct {
	ID   string // int -> string: incompatible
	Name string
}

type Tiny struct{ ID int8 }

func schemaEvolution() {
	fmt.Println("\n== 3. schema evolution ==")
	var buf bytes.Buffer
	_ = gob.NewEncoder(&buf).Encode(UserV1{ID: 300, Name: "Perry", Email: "p@example.com"})
	data := buf.Bytes()

	var v2 UserV2
	err := gob.NewDecoder(bytes.NewReader(data)).Decode(&v2)
	fmt.Printf("V1 -> V2: %+v err=%v\n", v2, err)

	var bad UserBadType
	err = gob.NewDecoder(bytes.NewReader(data)).Decode(&bad)
	fmt.Println("V1 -> int field as string:", err)

	var tiny Tiny
	err = gob.NewDecoder(bytes.NewReader(data)).Decode(&tiny)
	fmt.Println("V1 -> ID int8 (300 overflows):", err)

	type Unrelated struct{ Foo, Bar string }
	var u Unrelated
	err = gob.NewDecoder(bytes.NewReader(data)).Decode(&u)
	fmt.Println("V1 -> no common fields:", err)
}

// ---------- 4. Zero values are not transmitted ----------

type Config struct {
	Retries int
	Debug   bool
	Name    string
}

func zeroValuesNotSent() {
	fmt.Println("\n== 4. zero values are not sent ==")
	var buf bytes.Buffer
	_ = gob.NewEncoder(&buf).Encode(Config{Retries: 0, Debug: false, Name: "prod"})

	// Decoding into a struct that already holds data: zero fields from
	// the sender never arrive, so old values survive.
	cfg := Config{Retries: 5, Debug: true, Name: "old"}
	_ = gob.NewDecoder(&buf).Decode(&cfg)
	fmt.Printf("decoded into reused struct: %+v\n", cfg)

	// Fix: always decode into a fresh zero value.
	buf.Reset()
	_ = gob.NewEncoder(&buf).Encode(Config{Name: "prod"})
	var fresh Config
	_ = gob.NewDecoder(&buf).Decode(&fresh)
	fmt.Printf("decoded into fresh struct:  %+v\n", fresh)

	// A struct whose fields are all zero still encodes fine.
	buf.Reset()
	err := gob.NewEncoder(&buf).Encode(Config{})
	fmt.Println("all-zero struct encode err:", err, "bytes:", buf.Len())
}

// ---------- 5. Interfaces need gob.Register ----------

type Shape interface{ Area() float64 }

type Circle struct{ R float64 }
type Rect struct{ W, H float64 }

func (c Circle) Area() float64 { return 3 * c.R * c.R } // pi ~= 3 to keep output short
func (r Rect) Area() float64   { return r.W * r.H }

type Drawing struct{ Shapes []Shape }

func interfacesNeedRegister() {
	fmt.Println("\n== 5. interface values need gob.Register ==")
	d := Drawing{Shapes: []Shape{Circle{R: 1}, Rect{W: 2, H: 3}}}

	var buf bytes.Buffer
	err := gob.NewEncoder(&buf).Encode(d)
	fmt.Println("before Register:", err)

	gob.Register(Circle{})
	gob.Register(Rect{})

	buf.Reset()
	if err := gob.NewEncoder(&buf).Encode(d); err != nil {
		panic(err)
	}
	var out Drawing
	if err := gob.NewDecoder(&buf).Decode(&out); err != nil {
		panic(err)
	}
	for _, s := range out.Shapes {
		fmt.Printf("%T area=%.0f\n", s, s.Area())
	}
}

// ---------- 6. Things gob refuses ----------

type OnlyPrivate struct{ a, b int }

type WithFunc struct {
	Name string
	Fn   func() // func and chan fields are ignored (not an error)
}

type WithPtrs struct{ Items []*Point }

func refused() {
	fmt.Println("\n== 6. what gob refuses ==")
	var buf bytes.Buffer

	err := gob.NewEncoder(&buf).Encode(OnlyPrivate{1, 2})
	fmt.Println("no exported fields:", err)

	buf.Reset()
	err = gob.NewEncoder(&buf).Encode(WithFunc{Name: "x", Fn: func() {}})
	fmt.Println("func field ignored, err:", err)

	buf.Reset()
	err = gob.NewEncoder(&buf).Encode(WithPtrs{Items: []*Point{{1, 2}, nil}})
	fmt.Println("nil pointer inside slice:", err)

	buf.Reset()
	// A top-level nil pointer is not an error: Encode panics.
	func() {
		defer func() { fmt.Println("top-level nil pointer: panic:", recover()) }()
		var nilPtr *Point
		_ = gob.NewEncoder(&buf).Encode(nilPtr)
	}()
}

// ---------- 7. Custom encoding with BinaryMarshaler ----------

// Celsius is stored internally as tenths of a degree but sent as text.
type Celsius struct{ tenths int }

func (c Celsius) MarshalBinary() ([]byte, error) {
	return []byte(fmt.Sprintf("%d.%d", c.tenths/10, c.tenths%10)), nil
}

func (c *Celsius) UnmarshalBinary(b []byte) error {
	var whole, frac int
	if _, err := fmt.Sscanf(string(b), "%d.%d", &whole, &frac); err != nil {
		return err
	}
	c.tenths = whole*10 + frac
	return nil
}

type Reading struct {
	Sensor string
	Temp   Celsius // unexported field inside, but MarshalBinary handles it
}

func customMarshal() {
	fmt.Println("\n== 7. custom encoding via BinaryMarshaler ==")
	var buf bytes.Buffer
	_ = gob.NewEncoder(&buf).Encode(Reading{Sensor: "s1", Temp: Celsius{tenths: 235}})
	fmt.Println("payload contains \"23.5\":", strings.Contains(buf.String(), "23.5"))

	var r Reading
	if err := gob.NewDecoder(&buf).Decode(&r); err != nil {
		panic(err)
	}
	fmt.Printf("decoded: %s tenths=%d\n", r.Sensor, r.Temp.tenths)
}

// ---------- 8. Deep copy helper (and its cost) ----------

func deepCopy[T any](src T) (T, error) {
	var buf bytes.Buffer
	var dst T
	if err := gob.NewEncoder(&buf).Encode(src); err != nil {
		return dst, err
	}
	err := gob.NewDecoder(&buf).Decode(&dst)
	return dst, err
}

func deepCopyDemo() {
	fmt.Println("\n== 8. deep copy via gob ==")
	orig := User{ID: 1, Name: "a", Tags: []string{"x"}, Home: &Address{City: "Taipei"}}
	cp, err := deepCopy(orig)
	if err != nil {
		panic(err)
	}
	cp.Tags[0] = "changed"
	cp.Home.City = "Tainan"
	fmt.Println("orig:", orig.Tags, orig.Home.City, "| copy:", cp.Tags, cp.Home.City)

	// Gotcha: an empty (non-nil) slice comes back nil.
	empty, _ := deepCopy(User{Tags: []string{}})
	fmt.Println("empty slice after copy is nil:", empty.Tags == nil)
}

func main() {
	basicRoundTrip()
	typeInfoOncePerStream()
	schemaEvolution()
	zeroValuesNotSent()
	interfacesNeedRegister()
	refused()
	customMarshal()
	deepCopyDemo()
}
