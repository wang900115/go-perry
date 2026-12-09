// Package main demonstrates encoding/base64 and encoding/hex:
// alphabets, padding, error offsets, line breaks, strictness,
// streaming encoders, buffer sizing, and []byte in JSON.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

func main() {
	data := []byte{0xfb, 0xff, 0xfe, 'h', 'i'} // bytes chosen to hit '+' and '/'

	// 1. Four encodings = two alphabets x (padded | raw).
	fmt.Println("== 1. alphabets and padding ==")
	fmt.Printf("StdEncoding    %q\n", base64.StdEncoding.EncodeToString(data))
	fmt.Printf("RawStdEncoding %q\n", base64.RawStdEncoding.EncodeToString(data))
	fmt.Printf("URLEncoding    %q\n", base64.URLEncoding.EncodeToString(data))
	fmt.Printf("RawURLEncoding %q\n", base64.RawURLEncoding.EncodeToString(data))

	// 2. Decoding with the wrong variant fails with the byte offset.
	fmt.Println("\n== 2. wrong variant -> CorruptInputError ==")
	urlText := base64.RawURLEncoding.EncodeToString(data)
	_, err := base64.StdEncoding.DecodeString(urlText)
	var cie base64.CorruptInputError
	if errors.As(err, &cie) {
		fmt.Printf("Std decoding %q: %v (offset %d = %q)\n", urlText, err, int64(cie), urlText[cie])
	}
	_, err = base64.RawURLEncoding.DecodeString(urlText + "=")
	fmt.Println("Raw decoder given padding:", err)

	// 3. '\r' and '\n' are silently skipped; other whitespace is not.
	fmt.Println("\n== 3. line breaks are ignored ==")
	wrapped := "aGVsbG8s\r\nIGdvcGhl\ncg=="
	out, err := base64.StdEncoding.DecodeString(wrapped)
	fmt.Printf("%q -> %q err=%v\n", wrapped, out, err)
	_, err = base64.StdEncoding.DecodeString("aGVs bG8=")
	fmt.Println("with a space:", err)

	// 4. Non-canonical input: trailing bits must be zero only in Strict mode.
	fmt.Println("\n== 4. Strict ==")
	for _, s := range []string{"aGk=", "aGl="} { // both decode to "hi"
		lax, err1 := base64.StdEncoding.DecodeString(s)
		_, err2 := base64.StdEncoding.Strict().DecodeString(s)
		fmt.Printf("%s lax=%q err=%v | strict err=%v\n", s, lax, err1, err2)
	}

	// 5. DecodedLen is an upper bound: always slice with the returned n.
	fmt.Println("\n== 5. buffer sizing ==")
	src := []byte("aGk=")
	dst := make([]byte, base64.StdEncoding.DecodedLen(len(src)))
	n, _ := base64.StdEncoding.Decode(dst, src)
	fmt.Printf("EncodedLen(2)=%d DecodedLen(4)=%d n=%d dst=%q dst[:n]=%q\n",
		base64.StdEncoding.EncodedLen(2), len(dst), n, dst, dst[:n])
	buf := base64.RawURLEncoding.AppendEncode([]byte("token="), []byte("hi?"))
	fmt.Printf("AppendEncode -> %s\n", buf)

	// 6. Streaming: the encoder buffers up to 2 bytes until Close.
	fmt.Println("\n== 6. NewEncoder needs Close ==")
	var sb strings.Builder
	enc := base64.NewEncoder(base64.StdEncoding, &sb)
	io.WriteString(enc, "hello")
	fmt.Printf("before Close: %q\n", sb.String())
	enc.Close()
	fmt.Printf("after  Close: %q\n", sb.String())
	dec := base64.NewDecoder(base64.StdEncoding, strings.NewReader(sb.String()))
	plain, _ := io.ReadAll(dec)
	fmt.Printf("NewDecoder  : %q\n", plain)

	// 7. encoding/hex: 2 chars per byte, errors for odd length and bad chars.
	fmt.Println("\n== 7. hex ==")
	fmt.Println(hex.EncodeToString([]byte("Go!")))
	_, err = hex.DecodeString("abc")
	fmt.Println("odd length:", err, errors.Is(err, hex.ErrLength))
	_, err = hex.DecodeString("zz")
	fmt.Println("bad char  :", err)
	fmt.Print(hex.Dump([]byte("encoding/hex.Dump!")))

	// 8. encoding/json encodes []byte as padded standard base64.
	fmt.Println("\n== 8. []byte in JSON ==")
	type Msg struct {
		Sig []byte `json:"sig"`
	}
	j, _ := json.Marshal(Msg{Sig: data})
	fmt.Println(string(j))
	var m Msg
	err = json.Unmarshal([]byte(`{"sig":"-_-"}`), &m)
	fmt.Println("URL-safe text into []byte:", err)

	// Bonus: the same bytes compared after a round trip.
	back, _ := base64.URLEncoding.DecodeString(base64.URLEncoding.EncodeToString(data))
	fmt.Println("\nround trip equal:", bytes.Equal(back, data))
}
