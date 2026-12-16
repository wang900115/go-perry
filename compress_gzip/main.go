// Package main demonstrates compress/gzip: streaming compression with
// gzip.Writer, why Close matters, header metadata, CRC-32 integrity checks
// that only fire at EOF, multistream files, compression levels, and capping
// decompressed output against decompression bombs.
package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// gz compresses data in one shot. Close (not Flush) writes the final
// deflate block and the 8-byte trailer (CRC-32 + size).
func gz(data []byte, level int) []byte {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		panic(err)
	}
	if _, err := zw.Write(data); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// gunzip decompresses everything and returns the data plus the error that
// io.ReadAll saw. Integrity errors only show up at the end of the stream.
func gunzip(compressed []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

func main() {
	text := []byte(strings.Repeat("the quick brown fox jumps over the lazy dog\n", 200))

	fmt.Println("== 1. Round trip ==")
	c := gz(text, gzip.DefaultCompression)
	out, err := gunzip(c)
	fmt.Printf("  original %d bytes -> compressed %d bytes\n", len(text), len(c))
	fmt.Printf("  magic bytes: % x (1f 8b = gzip, 08 = deflate)\n", c[:3])
	fmt.Println("  round trip equal:", bytes.Equal(out, text), "err:", err)

	fmt.Println("\n== 2. Forgetting Close truncates the stream ==")
	var noClose bytes.Buffer
	zw := gzip.NewWriter(&noClose)
	zw.Write(text)
	zw.Flush() // pushes pending data but writes no trailer
	_, err = gunzip(noClose.Bytes())
	fmt.Println("  Flush without Close:", err)
	fmt.Println("  is io.ErrUnexpectedEOF:", errors.Is(err, io.ErrUnexpectedEOF))

	fmt.Println("\n== 3. Header metadata (set before the first Write) ==")
	var hb bytes.Buffer
	zw = gzip.NewWriter(&hb)
	zw.Name = "report.txt"
	zw.Comment = "daily export"
	zw.ModTime = time.Date(2026, 12, 16, 9, 30, 15, 999, time.UTC) // stored as Unix seconds
	zw.Write([]byte("hello\n"))
	zw.Close()
	zr, _ := gzip.NewReader(&hb)
	body, _ := io.ReadAll(zr)
	fmt.Printf("  Name=%q Comment=%q\n", zr.Name, zr.Comment)
	fmt.Println("  ModTime (UTC):", zr.ModTime.UTC().Format(time.RFC3339Nano), "(sub-second part dropped)")
	fmt.Printf("  body=%q\n", body)

	fmt.Println("\n== 4. Corruption is reported only at EOF ==")
	bad := bytes.Clone(c)
	bad[len(bad)-8] ^= 0xFF // flip a byte of the stored CRC-32 in the trailer
	out, err = gunzip(bad)
	fmt.Println("  bytes already returned:", len(out))
	fmt.Println("  error at EOF:", err)
	fmt.Println("  is gzip.ErrChecksum:", errors.Is(err, gzip.ErrChecksum))
	_, err = gunzip([]byte("plain text, not gzip"))
	fmt.Println("  not gzip:", err, "| is gzip.ErrHeader:", errors.Is(err, gzip.ErrHeader))

	fmt.Println("\n== 5. Multistream: concatenated members ==")
	joined := append(gz([]byte("part one\n"), gzip.DefaultCompression), gz([]byte("part two\n"), gzip.DefaultCompression)...)
	out, _ = gunzip(joined)
	fmt.Printf("  default reader: %q\n", out)
	br := bytes.NewReader(joined) // implements io.ByteReader, so Reset can continue right after a member
	zr, _ = gzip.NewReader(br)
	for i := 1; ; i++ {
		zr.Multistream(false)
		member, _ := io.ReadAll(zr)
		fmt.Printf("  member %d: %q\n", i, member)
		if err := zr.Reset(br); err == io.EOF {
			break
		}
	}

	fmt.Println("\n== 6. Compression levels ==")
	for _, lv := range []struct {
		name  string
		level int
	}{
		{"NoCompression", gzip.NoCompression},
		{"HuffmanOnly", gzip.HuffmanOnly},
		{"BestSpeed", gzip.BestSpeed},
		{"DefaultCompression", gzip.DefaultCompression},
		{"BestCompression", gzip.BestCompression},
	} {
		fmt.Printf("  %-18s (%2d): %5d bytes\n", lv.name, lv.level, len(gz(text, lv.level)))
	}
	_, err = gzip.NewWriterLevel(io.Discard, 42)
	fmt.Println("  level 42:", err)

	fmt.Println("\n== 7. Streaming with io.Pipe (no full copy in memory) ==")
	pr, pw := io.Pipe()
	go func() {
		zw := gzip.NewWriter(pw)
		for i := range 1000 {
			fmt.Fprintf(zw, "line %04d\n", i)
		}
		pw.CloseWithError(zw.Close()) // Close the gzip writer first, then the pipe
	}()
	zr, err = gzip.NewReader(pr)
	if err != nil {
		panic(err)
	}
	n, err := io.Copy(io.Discard, zr)
	fmt.Println("  decompressed bytes:", n, "err:", err)

	fmt.Println("\n== 8. Capping output against decompression bombs ==")
	bomb := gz(make([]byte, 10<<20), gzip.BestCompression) // 10 MiB of zeros
	fmt.Printf("  10 MiB of zeros compresses to %d bytes\n", len(bomb))
	const limit = 1 << 20
	zr, _ = gzip.NewReader(bytes.NewReader(bomb))
	n, _ = io.Copy(io.Discard, io.LimitReader(zr, limit+1))
	if n > limit {
		fmt.Printf("  rejected: output exceeds %d bytes\n", limit)
	}
}
