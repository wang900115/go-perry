// Package main demonstrates bytes.Buffer in depth: the zero value, the read
// offset vs the write end (Len, Cap, Available), Bytes/Next aliasing vs String
// copying, Grow and how the buffer grows (64-byte bootstrap, sliding data
// down, reallocating), Reset/Truncate keeping capacity, ReadFrom/WriteTo as
// the io.Copy fast path, UnreadByte/UnreadRune rules, the copy-by-value bug,
// AvailableBuffer with strconv.AppendInt, Buffer vs strings.Builder vs
// bytes.Reader, and reusing buffers with sync.Pool.
package main

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func main() {
	zeroValue()
	aliasing()
	growth()
	resetTruncate()
	copyFastPath()
	unread()
	copyByValue()
	availableBuffer()
	compareTypes()
	pooling()
}

// 1. The zero value is ready to use. Unread data is buf[off:len(buf)]:
// reads advance off, writes append at len(buf).
func zeroValue() {
	fmt.Println("== 1. zero value, Len vs Cap ==")
	var b bytes.Buffer // no constructor needed
	fmt.Printf("zero:        Len=%d Cap=%d\n", b.Len(), b.Cap())

	b.WriteString("hello world")
	fmt.Printf("after write: Len=%d Cap=%d Available=%d\n", b.Len(), b.Cap(), b.Available())

	p := make([]byte, 6)
	n, _ := b.Read(p)
	fmt.Printf("read %d %q:  Len=%d Cap=%d unread=%q\n", n, p[:n], b.Len(), b.Cap(), b.String())

	rest, _ := io.ReadAll(&b)
	n, err := b.Read(p)
	fmt.Printf("drained %q, next Read: n=%d err=%v\n", rest, n, err)
	fmt.Println()
}

// 2. Bytes and Next return slices of the internal array; String copies.
func aliasing() {
	fmt.Println("== 2. Bytes/Next alias, String copies ==")
	var b bytes.Buffer
	b.WriteString("abc")
	view := b.Bytes()
	snap := b.String()
	view[0] = 'X'
	fmt.Printf("after view[0]='X': buffer=%q snapshot=%q\n", b.String(), snap)

	next := b.Next(2) // consumes 2 bytes, returns a view of them
	fmt.Printf("Next(2)=%q, unread=%q\n", next, b.String())
	b.Reset()
	b.WriteString("zz") // reuses the same array
	fmt.Printf("after Reset+Write: Next result now %q\n", next)

	kept := bytes.Clone(b.Bytes()) // copy what you want to keep
	b.WriteString("!")
	b.Bytes()[0] = '?'
	fmt.Printf("buffer now %q, cloned copy unaffected: %q\n", b.String(), kept)
	fmt.Println()
}

// 3. How the buffer grows (see grow in $GOROOT/src/bytes/buffer.go).
func growth() {
	fmt.Println("== 3. Grow and growth strategy ==")
	var small bytes.Buffer
	small.WriteByte('x')
	fmt.Printf("first small write: Cap=%d (bootstrap)\n", small.Cap())

	var b bytes.Buffer
	b.Write(make([]byte, 60))
	base := &b.Bytes()[0]     // start of the backing array
	b.Next(50)                // 10 unread bytes at off=50
	b.Write(make([]byte, 20)) // 20 <= 64/2-10: slide the data down, no allocation
	fmt.Printf("slide down: Len=%d Cap=%d data now at front of same array=%t\n",
		b.Len(), b.Cap(), &b.Bytes()[0] == base)
	b.Write(make([]byte, 40)) // does not fit: new array of at least 2*cap
	fmt.Printf("reallocate: Len=%d Cap=%d\n", b.Len(), b.Cap())

	var pre bytes.Buffer
	pre.Grow(1000)
	start := &pre.AvailableBuffer()[:1][0]
	for range 100 {
		pre.WriteString("0123456789")
	}
	fmt.Printf("Grow(1000) then 1000 bytes: Len=%d Cap>=1000=%t same array=%t\n",
		pre.Len(), pre.Cap() >= 1000, &pre.Bytes()[0] == start)
	fmt.Println()
}

// 4. Reset and Truncate keep the allocated storage.
func resetTruncate() {
	fmt.Println("== 4. Reset and Truncate ==")
	var b bytes.Buffer
	b.WriteString("hello, world")
	c := b.Cap()
	b.Truncate(5)
	fmt.Printf("Truncate(5): %q, same Cap=%t\n", b.String(), b.Cap() == c)
	b.Reset()
	fmt.Printf("Reset:       %q Len=%d, same Cap=%t\n", b.String(), b.Len(), b.Cap() == c)
	fmt.Println()
}

type countingWriter struct{ writes []int }

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes = append(w.writes, len(p))
	return len(p), nil
}

type countingReader struct {
	r     io.Reader
	sizes []int
}

func (c *countingReader) Read(p []byte) (int, error) {
	c.sizes = append(c.sizes, len(p))
	return c.r.Read(p)
}

// 5. io.Copy uses src.WriteTo or dst.ReadFrom when available.
func copyFastPath() {
	fmt.Println("== 5. WriteTo/ReadFrom and io.Copy ==")
	var src bytes.Buffer
	src.WriteString(strings.Repeat("a", 100000))
	w := &countingWriter{}
	n, _ := io.Copy(w, &src) // calls src.WriteTo(w)
	fmt.Printf("io.Copy from Buffer: %d bytes in %d Write call(s), Buffer Len=%d\n", n, len(w.writes), src.Len())

	var dst bytes.Buffer
	cr := &countingReader{r: strings.NewReader("hello")}
	n, _ = io.Copy(&dst, cr) // calls dst.ReadFrom(cr)
	fmt.Printf("io.Copy into Buffer: %d bytes, %d Read calls, first Read len>=MinRead(%d)=%t\n",
		n, len(cr.sizes), bytes.MinRead, cr.sizes[0] >= bytes.MinRead)
	fmt.Println()
}

// 6. UnreadRune only after ReadRune; UnreadByte after any successful read.
// A write in between invalidates both.
func unread() {
	fmt.Println("== 6. UnreadByte and UnreadRune ==")
	b := bytes.NewBufferString("héllo")
	r1, _, _ := b.ReadRune()
	r2, size, _ := b.ReadRune()
	fmt.Printf("ReadRune: %q then %q (size %d)\n", r1, r2, size)
	fmt.Println("UnreadRune:", b.UnreadRune())
	fmt.Println("UnreadRune again:", b.UnreadRune())
	r3, _, _ := b.ReadRune()
	fmt.Printf("ReadRune: %q\n", r3)

	c, _ := b.ReadByte()
	fmt.Printf("ReadByte: %q, UnreadRune: %v\n", c, b.UnreadRune())
	c, _ = b.ReadByte()
	fmt.Printf("ReadByte: %q, UnreadByte: %v\n", c, b.UnreadByte())
	b.ReadByte()
	b.WriteString("!")
	fmt.Println("after a Write, UnreadByte:", b.UnreadByte())
	fmt.Println()
}

// 7. Copying a non-zero Buffer copies the slice header, so both copies
// share the same array. go vet cannot detect this.
func copyByValue() {
	fmt.Println("== 7. do not copy a Buffer by value ==")
	var a bytes.Buffer
	a.WriteString("hi")
	b := a // copies buf, off and lastRead: same backing array
	b.WriteString("!!")
	a.WriteString("??") // writes into the bytes b thinks it owns
	fmt.Printf("a=%q b=%q\n", a.String(), b.String())
	fmt.Println("fix: pass and store *bytes.Buffer")
	fmt.Println()
}

func appendInts(b *bytes.Buffer, nums []int) {
	for _, n := range nums {
		dst := b.AvailableBuffer() // len 0, cap = b.Available()
		dst = strconv.AppendInt(dst, int64(n), 10)
		dst = append(dst, ' ')
		b.Write(dst) // dst already sits at the write end: no growth, no allocation
	}
}

func itoaInts(b *bytes.Buffer, nums []int) {
	for _, n := range nums {
		b.WriteString(strconv.Itoa(n)) // allocates a string per number
		b.WriteByte(' ')
	}
}

// 8. Go 1.21 AvailableBuffer: append directly into the free space.
func availableBuffer() {
	fmt.Println("== 8. AvailableBuffer + strconv.AppendInt ==")
	nums := []int{123456, 789012, 345678}
	var b bytes.Buffer
	b.Grow(256)
	appendInts(&b, nums)
	fmt.Printf("output: %q\n", b.String())

	allocsAppend := testing.AllocsPerRun(100, func() { b.Reset(); appendInts(&b, nums) })
	allocsItoa := testing.AllocsPerRun(100, func() { b.Reset(); itoaInts(&b, nums) })
	fmt.Printf("allocs per run: AvailableBuffer=%.0f Itoa+WriteString=%.0f\n", allocsAppend, allocsItoa)
	fmt.Println()
}

// 9. Buffer (read+write, consumed by reads), strings.Builder (write-only,
// String without copy), bytes.Reader (read-only, Seek/ReadAt, not consumed).
func compareTypes() {
	fmt.Println("== 9. Buffer vs strings.Builder vs bytes.Reader ==")
	data := []byte("go")

	buf := bytes.NewBuffer(data) // takes ownership of data
	first, _ := io.ReadAll(buf)
	second, _ := io.ReadAll(buf)
	fmt.Printf("Buffer: first read %q, second read %q (consumed)\n", first, second)

	rd := bytes.NewReader(data)
	first, _ = io.ReadAll(rd)
	rd.Seek(0, io.SeekStart)
	second, _ = io.ReadAll(rd)
	fmt.Printf("Reader: first read %q, after Seek(0) %q (source untouched)\n", first, second)

	var sb strings.Builder
	sb.WriteString("built")
	fmt.Printf("Builder: %q (write-only, String() shares memory)\n", sb.String())
	fmt.Println()
}

const maxPooledCap = 64 << 10

var bufPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func getBuf() *bytes.Buffer { return bufPool.Get().(*bytes.Buffer) }

// putBuf returns b to the pool unless it grew too large, so one huge
// request does not keep a huge array alive for every later user.
func putBuf(b *bytes.Buffer) bool {
	if b.Cap() > maxPooledCap {
		return false
	}
	b.Reset()
	bufPool.Put(b)
	return true
}

// 10. Reuse buffers with sync.Pool, but drop oversized ones.
func pooling() {
	fmt.Println("== 10. sync.Pool reuse ==")
	b := getBuf()
	fmt.Fprintf(b, "request %d", 1)
	fmt.Printf("used %q, returned to pool: %t\n", b.String(), putBuf(b))

	big := getBuf()
	big.Write(make([]byte, 1<<20))
	fmt.Printf("used %d bytes, returned to pool: %t\n", big.Len(), putBuf(big))
}
