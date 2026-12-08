// Command encoding_base64 demonstrates encoding/base64 and encoding/hex:
// the four base64 variants, padding, wrong-alphabet errors, buffer sizing,
// ignored newlines, streaming encoders that must be closed, Strict mode,
// the Go 1.22 Append* helpers, and hex encoding/dumping.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func main() {
	variants()
	wrongAlphabet()
	sizing()
	newlines()
	streaming()
	strict()
	appendAPI()
	hexDemo()
}

// 1. Same bytes, four encodings. Only characters 62/63 and padding differ.
func variants() {
	fmt.Println("== 1. four variants ==")
	data := []byte{0xfb, 0xff, 0xbf} // chosen so the output uses chars 62 and 63
	short := []byte{0xfb, 0xff}      // 2 bytes -> needs 1 padding char
	encs := []struct {
		name string
		enc  *base64.Encoding
	}{
		{"StdEncoding   ", base64.StdEncoding},
		{"URLEncoding   ", base64.URLEncoding},
		{"RawStdEncoding", base64.RawStdEncoding},
		{"RawURLEncoding", base64.RawURLEncoding},
	}
	for _, e := range encs {
		fmt.Printf("%s %q %q\n", e.name, e.enc.EncodeToString(data), e.enc.EncodeToString(short))
	}
	fmt.Println()
}

// 2. Decoding with the wrong variant fails with CorruptInputError (a byte offset).
func wrongAlphabet() {
	fmt.Println("== 2. wrong variant -> CorruptInputError ==")
	// A JWT-style segment: URL alphabet, no padding.
	seg := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"perry?>"}`))
	fmt.Println("segment:", seg)

	try := func(name string, enc *base64.Encoding) {
		b, err := enc.DecodeString(seg)
		var cie base64.CorruptInputError
		switch {
		case errors.As(err, &cie):
			fmt.Printf("%-14s error: %v (offset %d)\n", name, err, int64(cie))
		case err != nil:
			fmt.Printf("%-14s error: %v\n", name, err)
		default:
			fmt.Printf("%-14s ok: %s\n", name, b)
		}
	}
	try("StdEncoding", base64.StdEncoding)
	try("URLEncoding", base64.URLEncoding)
	try("RawURLEncoding", base64.RawURLEncoding)
	fmt.Println()
}

// 3. EncodedLen is exact; DecodedLen is only an upper bound for padded input.
func sizing() {
	fmt.Println("== 3. EncodedLen / DecodedLen / n ==")
	for _, s := range []string{"a", "ab", "abc"} {
		enc := base64.StdEncoding.EncodeToString([]byte(s))
		dst := make([]byte, base64.StdEncoding.DecodedLen(len(enc)))
		n, err := base64.StdEncoding.Decode(dst, []byte(enc))
		fmt.Printf("%-5q -> %-6q EncodedLen=%d DecodedLen=%d n=%d dst=%q dst[:n]=%q err=%v\n",
			s, enc, base64.StdEncoding.EncodedLen(len(s)), len(dst), n, dst, dst[:n], err)
	}
	fmt.Println("RawStd DecodedLen(3) =", base64.RawStdEncoding.DecodedLen(3), "(exact for unpadded)")
	fmt.Println()
}

// 4. The decoder skips '\r' and '\n' but not spaces.
func newlines() {
	fmt.Println("== 4. newlines are ignored, spaces are not ==")
	wrapped := "SGVsbG8s\r\nIEdvcGhl\nciE="
	b, err := base64.StdEncoding.DecodeString(wrapped)
	fmt.Printf("CRLF-wrapped: %q err=%v\n", b, err)
	_, err = base64.StdEncoding.DecodeString("SGVsbG8s IEdvcGhlciE=")
	fmt.Printf("with space:   err=%v\n", err)
	fmt.Println()
}

// 5. NewEncoder buffers a partial 3-byte group until Close.
func streaming() {
	fmt.Println("== 5. streaming encoder needs Close ==")
	var buf bytes.Buffer
	w := base64.NewEncoder(base64.StdEncoding, &buf)
	io.WriteString(w, "Gopher!") // 7 bytes = 2 full groups + 1 leftover byte
	fmt.Printf("before Close: %q\n", buf.String())
	w.Close()
	fmt.Printf("after  Close: %q\n", buf.String())

	r := base64.NewDecoder(base64.StdEncoding, strings.NewReader(buf.String()))
	out, err := io.ReadAll(r)
	fmt.Printf("decoded back: %q err=%v\n", out, err)

	// Streaming straight to stdout works the same way.
	fmt.Print("to stdout:    ")
	enc := base64.NewEncoder(base64.StdEncoding, os.Stdout)
	enc.Write([]byte("hi"))
	enc.Close()
	fmt.Println()
	fmt.Println()
}

// 6. Strict mode rejects non-zero padding bits (non-canonical encodings).
func strict() {
	fmt.Println("== 6. Strict ==")
	for _, s := range []string{"QQ==", "QR=="} {
		lax, err1 := base64.StdEncoding.DecodeString(s)
		str, err2 := base64.StdEncoding.Strict().DecodeString(s)
		fmt.Printf("%s lax=%q err=%v | strict=%q err=%v\n", s, lax, err1, str, err2)
	}
	fmt.Println()
}

// 7. Go 1.22 AppendEncode/AppendDecode grow an existing slice.
func appendAPI() {
	fmt.Println("== 7. AppendEncode / AppendDecode (Go 1.22) ==")
	line := []byte("Authorization: Basic ")
	line = base64.StdEncoding.AppendEncode(line, []byte("perry:s3cret"))
	fmt.Println(string(line))

	user, err := base64.StdEncoding.AppendDecode([]byte("user="), []byte("cGVycnk="))
	fmt.Printf("%s err=%v\n", user, err)
	fmt.Println()
}

// 8. hex: 2 chars per byte, strict about length and characters.
func hexDemo() {
	fmt.Println("== 8. encoding/hex ==")
	sum := []byte{0xde, 0xad, 0xbe, 0xef}
	fmt.Println("EncodeToString:", hex.EncodeToString(sum))
	b, err := hex.DecodeString("DEADbeef")
	fmt.Printf("DecodeString(\"DEADbeef\"): % x err=%v\n", b, err)
	_, err = hex.DecodeString("abc")
	fmt.Printf("odd length: err=%v (ErrLength=%t)\n", err, errors.Is(err, hex.ErrLength))
	_, err = hex.DecodeString("zz")
	var ibe hex.InvalidByteError
	fmt.Printf("bad char:   err=%v (InvalidByteError=%t)\n", err, errors.As(err, &ibe))
	fmt.Print(hex.Dump([]byte("Hello, Gopher!\x00\x01")))
}
