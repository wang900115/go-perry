// Command crypto_aesgcm shows authenticated encryption with AES-GCM from
// crypto/aes and crypto/cipher: key sizes, the Seal/Open API, the
// nonce||ciphertext||tag layout, tamper detection, additional data (AAD),
// why a reused nonce is catastrophic, and Go 1.24 NewGCMWithRandomNonce.
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

func main() {
	section("1. Keys: AES-128/192/256 need exactly 16/24/32 bytes")
	for _, n := range []int{16, 20, 32} {
		_, err := aes.NewCipher(make([]byte, n))
		fmt.Printf("key %2d bytes -> err=%v\n", n, err)
	}
	key := make([]byte, 32)
	rand.Read(key) // crypto/rand.Read never returns an error since Go 1.24
	fmt.Println("random 32-byte key generated (AES-256)")

	section("2. Seal/Open with an explicit nonce")
	aead := mustGCM(key)
	fmt.Println("NonceSize =", aead.NonceSize(), "Overhead (tag) =", aead.Overhead())
	plaintext := []byte("transfer 100 to bob")
	nonce := make([]byte, aead.NonceSize())
	rand.Read(nonce)
	// Seal(dst, nonce, plaintext, aad) APPENDS ciphertext+tag to dst.
	// Passing nonce as dst gives the common layout nonce||ciphertext||tag.
	sealed := aead.Seal(nonce, nonce, plaintext, nil)
	fmt.Printf("plaintext %d bytes -> sealed %d bytes (12 nonce + %d ct + 16 tag)\n",
		len(plaintext), len(sealed), len(plaintext))
	n, ct := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	opened, err := aead.Open(nil, n, ct, nil)
	fmt.Printf("Open -> %q, err=%v\n", opened, err)

	section("3. Tampering: flip one bit and Open fails")
	tampered := bytes.Clone(sealed)
	tampered[12] ^= 0x01 // first ciphertext byte
	out, err := aead.Open(nil, tampered[:12], tampered[12:], nil)
	fmt.Printf("Open(tampered) -> out=%q, err=%v\n", out, err)
	_, err = aead.Open(nil, sealed[:12], sealed[12:len(sealed)-1], nil)
	fmt.Println("Open(truncated) -> err =", err)

	section("4. Additional data (AAD): authenticated, not encrypted")
	aad := []byte("user=42")
	rec := aead.Seal(nil, nonce, []byte(`{"balance":100}`), aad)
	_, err = aead.Open(nil, nonce, rec, []byte("user=42"))
	fmt.Println("open with user=42 ->", errOK(err))
	_, err = aead.Open(nil, nonce, rec, []byte("user=99"))
	fmt.Println("open with user=99 ->", errOK(err), "(record cannot be moved to another user)")

	section("5. Nonce reuse: same key + same nonce leaks plaintext")
	fixedKey := bytes.Repeat([]byte{0x11}, 16)
	fixedNonce := bytes.Repeat([]byte{0x22}, 12)
	g := mustGCM(fixedKey)
	c1 := g.Seal(nil, fixedNonce, []byte("attack at dawn!!"), nil)
	c1again := g.Seal(nil, fixedNonce, []byte("attack at dawn!!"), nil)
	c2 := g.Seal(nil, fixedNonce, []byte("retreat at noon!"), nil)
	fmt.Println("c1          =", hex.EncodeToString(c1[:16]))
	fmt.Println("c1 again    =", hex.EncodeToString(c1again[:16]), "(identical: equality leaks)")
	// GCM is CTR mode underneath: ct = pt XOR keystream(key, nonce).
	// Same keystream twice => c1 XOR c2 == p1 XOR p2.
	known := []byte("attack at dawn!!")
	recovered := make([]byte, 16)
	for i := range recovered {
		recovered[i] = c1[i] ^ c2[i] ^ known[i]
	}
	fmt.Printf("attacker knows p1, recovers p2 = %q (no key needed)\n", recovered)

	section("6. Go 1.24 NewGCMWithRandomNonce: nonce handled for you")
	block, _ := aes.NewCipher(key)
	rn, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	fmt.Println("NonceSize =", rn.NonceSize(), "Overhead =", rn.Overhead())
	s1 := rn.Seal(nil, nil, []byte("hello"), nil)
	s2 := rn.Seal(nil, nil, []byte("hello"), nil)
	fmt.Printf("len=%d, two seals of the same text equal? %v\n", len(s1), bytes.Equal(s1, s2))
	p, err := rn.Open(nil, nil, s1, nil)
	fmt.Printf("Open -> %q, err=%v\n", p, err)

	section("7. Helper: encrypt a cookie value as base64url")
	box := NewBox(key)
	token, _ := box.EncryptString("session=abc123", "cookie:sid")
	fmt.Println("token length =", len(token))
	v, err := box.DecryptString(token, "cookie:sid")
	fmt.Printf("decrypt -> %q, err=%v\n", v, err)
	_, err = box.DecryptString(token, "cookie:other")
	fmt.Println("wrong context ->", err)
	_, err = box.DecryptString("!!!", "cookie:sid")
	fmt.Println("bad base64 ->", err)
}

// Box wraps an AES-256-GCM AEAD with random nonces.
// The GCM AEAD keeps no per-message state, so one Box can be shared (see LESSON.md).
type Box struct{ aead cipher.AEAD }

var ErrDecrypt = errors.New("box: cannot decrypt")

func NewBox(key []byte) *Box {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	a, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return &Box{aead: a}
}

func (b *Box) EncryptString(plain, context string) (string, error) {
	sealed := b.aead.Seal(nil, nil, []byte(plain), []byte(context))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (b *Box) DecryptString(token, context string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDecrypt, err)
	}
	plain, err := b.aead.Open(nil, nil, raw, []byte(context))
	if err != nil {
		// Do not reveal why: tampered, wrong key, wrong context all look the same.
		return "", ErrDecrypt
	}
	return string(plain), nil
}

func mustGCM(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	a, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return a
}

func errOK(err error) string {
	if err == nil {
		return "ok"
	}
	return "error: " + err.Error()
}

func section(title string) { fmt.Printf("\n=== %s ===\n", title) }
