// Command archive_zip demonstrates archive/zip: the local-header / central
// directory layout, why Writer.Close is mandatory, random access through
// io.ReaderAt, CRC-32 checks at EOF, zip slip protection, zip.Reader as an
// fs.FS, Writer.AddFS, and declared sizes that can lie.
package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing/fstest"
	"time"
)

// fixed timestamp so the output is reproducible.
var stamp = time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)

func main() {
	archive := section1Write()
	section2ForgetClose()
	section3Read(archive)
	section4Checksum()
	section5ZipSlip()
	section6FS(archive)
	section7AddFS()
	section8LyingSizes()
}

// buildZip writes the given entries and returns the archive bytes.
func buildZip(files map[string]string, order []string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range order {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: stamp})
		if err != nil {
			log.Fatal(err)
		}
		io.WriteString(w, files[name])
	}
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

func section1Write() []byte {
	fmt.Println("== 1. Writing: entries, methods, Close writes the central directory ==")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// Create = CreateHeader with Method: Deflate and no timestamp.
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "docs/readme.txt", Method: zip.Deflate, Modified: stamp})
	io.WriteString(w, strings.Repeat("go-perry archive/zip lesson\n", 100))

	// Store = no compression (good for already-compressed data such as .jpg/.gz).
	w, _ = zw.CreateHeader(&zip.FileHeader{Name: "data/raw.bin", Method: zip.Store, Modified: stamp})
	w.Write([]byte{0xde, 0xad, 0xbe, 0xef})

	// A directory entry is just a name ending in "/" with no data.
	zw.CreateHeader(&zip.FileHeader{Name: "empty/", Modified: stamp})

	zw.SetComment("built by go-perry")
	zw.Flush() // push the buffered local entries to buf so we can measure them
	before := buf.Len()
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	b := buf.Bytes()
	fmt.Printf("  bytes before Close: %d, after Close: %d (central directory + end record)\n", before, len(b))
	fmt.Printf("  starts with local header PK\\x03\\x04: %v\n", bytes.HasPrefix(b, []byte("PK\x03\x04")))
	eocd := bytes.LastIndex(b, []byte("PK\x05\x06"))
	fmt.Printf("  end-of-central-directory record at offset %d of %d\n", eocd, len(b))
	fmt.Println()
	return b
}

func section2ForgetClose() {
	fmt.Println("== 2. Forgetting Close: no central directory, not a zip ==")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	io.WriteString(w, "hello")
	zw.Flush() // Flush only flushes buffered data; it does not finish the archive
	_, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	fmt.Printf("  NewReader: %v | is zip.ErrFormat: %v\n", err, errors.Is(err, zip.ErrFormat))
	fmt.Println()
}

func section3Read(archive []byte) {
	fmt.Println("== 3. Reading: io.ReaderAt + size, the central directory is at the end ==")
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("  comment: %q, entries: %d\n", zr.Comment, len(zr.File))
	for _, f := range zr.File {
		method := map[uint16]string{zip.Store: "Store", zip.Deflate: "Deflate"}[f.Method]
		fmt.Printf("  %-16s %-7s size=%4d compressed=%4d dir=%-5v mod=%s\n",
			f.Name, method, f.UncompressedSize64, f.CompressedSize64,
			f.FileInfo().IsDir(), f.Modified.UTC().Format(time.DateTime))
	}
	// Random access: open only the entry we want, no need to read the others.
	rc, _ := zr.File[1].Open()
	raw, err := io.ReadAll(rc)
	rc.Close()
	fmt.Printf("  data/raw.bin = % x err=%v\n", raw, err)
	fmt.Println()
}

func section4Checksum() {
	fmt.Println("== 4. CRC-32 is checked at EOF of each entry ==")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: "note.txt", Method: zip.Store})
	io.WriteString(w, "important numbers: 42")
	zw.Close()
	b := bytes.Clone(buf.Bytes())
	i := bytes.Index(b, []byte("42"))
	b[i] = '9' // silently corrupt one stored byte

	zr, _ := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	rc, _ := zr.File[0].Open()
	data, err := io.ReadAll(rc)
	rc.Close()
	fmt.Printf("  data returned anyway: %q\n", data)
	fmt.Printf("  err: %v | is zip.ErrChecksum: %v\n", err, errors.Is(err, zip.ErrChecksum))
	fmt.Println()
}

func section5ZipSlip() {
	fmt.Println("== 5. Zip slip: entry names are untrusted paths ==")
	b := buildZip(map[string]string{
		"ok/fine.txt":      "fine",
		"../../evil.txt":   "pwned",
		"/etc/cron.d/job":  "pwned",
		`..\windows\x.txt`: "pwned",
	}, []string{"ok/fine.txt", "../../evil.txt", "/etc/cron.d/job", `..\windows\x.txt`})

	// Default: archive/zip does not reject these names; checking is your job.
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	fmt.Printf("  default NewReader err: %v\n", err)

	// Opt in to the check (same as running with GODEBUG=zipinsecurepath=0).
	// The reader is still returned together with the error.
	os.Setenv("GODEBUG", "zipinsecurepath=0")
	zr2, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	os.Setenv("GODEBUG", "")
	fmt.Printf("  zipinsecurepath=0: err=%v | is ErrInsecurePath: %v | reader usable: %v\n",
		err, errors.Is(err, zip.ErrInsecurePath), zr2 != nil && len(zr2.File) == 4)

	dest := "out"
	for _, f := range zr.File {
		// Normalize backslashes first: on Windows "..\\x" is a parent path.
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if !filepath.IsLocal(filepath.FromSlash(name)) || strings.HasPrefix(name, "/") {
			fmt.Printf("  REJECT %-18q (not a local path)\n", f.Name)
			continue
		}
		fmt.Printf("  extract %-17q -> %s\n", f.Name, filepath.ToSlash(filepath.Join(dest, name)))
	}
	fmt.Println()
}

func section6FS(archive []byte) {
	fmt.Println("== 6. *zip.Reader is an fs.FS ==")
	zr, _ := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	var fsys fs.FS = zr
	fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		kind := "file"
		if d.IsDir() {
			kind = "dir "
		}
		fmt.Printf("  %s %s\n", kind, p)
		return nil
	})
	data, err := fs.ReadFile(fsys, "docs/readme.txt")
	fmt.Printf("  fs.ReadFile docs/readme.txt: %d bytes, err=%v\n", len(data), err)
	_, err = fs.ReadFile(fsys, "missing.txt")
	fmt.Printf("  missing: is fs.ErrNotExist: %v\n", errors.Is(err, fs.ErrNotExist))
	fmt.Println()
}

func section7AddFS() {
	fmt.Println("== 7. Writer.AddFS (Go 1.22): zip a whole fs.FS ==")
	src := fstest.MapFS{
		"site/index.html":    {Data: []byte("<h1>hi</h1>"), ModTime: stamp},
		"site/css/style.css": {Data: []byte("h1{color:red}"), ModTime: stamp},
		"site/img/logo.svg":  {Data: []byte("<svg/>"), ModTime: stamp},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := zw.AddFS(src); err != nil {
		log.Fatal(err)
	}
	zw.Close()
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	for _, f := range zr.File {
		fmt.Printf("  %s\n", f.Name)
	}
	fmt.Println()
}

func section8LyingSizes() {
	fmt.Println("== 8. Declared sizes are metadata: cap what you actually read ==")
	big := buildZip(map[string]string{"zeros.bin": strings.Repeat("\x00", 10<<20)}, []string{"zeros.bin"})
	zr, _ := zip.NewReader(bytes.NewReader(big), int64(len(big)))
	f := zr.File[0]
	fmt.Printf("  archive %d bytes, declares %d uncompressed bytes\n", len(big), f.UncompressedSize64)

	const max = 1 << 20
	if f.UncompressedSize64 > max {
		fmt.Printf("  quick reject by header: %d > %d\n", f.UncompressedSize64, max)
	}
	// The header can lie, so also cap the bytes actually decompressed.
	rc, _ := f.Open()
	n, _ := io.Copy(io.Discard, io.LimitReader(rc, max+1))
	rc.Close()
	if n > max {
		fmt.Printf("  rejected while reading: more than %d bytes\n", max)
	}
}
