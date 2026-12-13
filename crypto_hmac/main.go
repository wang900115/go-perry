// Command crypto_hmac shows hashing with crypto/sha256 and message
// authentication with crypto/hmac, ending with webhook-style signature
// verification.
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

func main() {
	section("1. sha256: one-shot vs streaming")
	sum := sha256.Sum256([]byte("abc")) // [32]byte, not a slice
	fmt.Println("Sum256(\"abc\") =", hex.EncodeToString(sum[:]))

	h := sha256.New() // hash.Hash is an io.Writer
	io.Copy(h, strings.NewReader("a"))
	io.WriteString(h, "bc") // Write on a hash.Hash never returns an error
	fmt.Println("streamed      =", hex.EncodeToString(h.Sum(nil)))
	fmt.Println("Size/BlockSize =", h.Size(), h.BlockSize())

	section("2. Sum(b) APPENDS to b, it does not hash b")
	prefix := []byte("ID:")
	out := h.Sum(prefix)
	fmt.Printf("len(out)=%d, starts with %q\n", len(out), out[:3])
	fmt.Println("Sum does not reset state; Sum again =", hex.EncodeToString(h.Sum(nil))[:16]+"...")
	h.Reset()
	fmt.Println("after Reset (empty input) =", hex.EncodeToString(h.Sum(nil))[:16]+"...")

	section("3. HMAC-SHA256 = hash + secret key")
	key := []byte("key")
	msg := []byte("The quick brown fox jumps over the lazy dog")
	mac := hmac.New(sha256.New, key) // pass the constructor, not sha256.New()
	mac.Write(msg)
	tag := mac.Sum(nil)
	fmt.Println("hex    =", hex.EncodeToString(tag))
	fmt.Println("base64 =", base64.StdEncoding.EncodeToString(tag))

	wrong := hmac.New(sha256.New, []byte("Key")) // one bit of key differs
	wrong.Write(msg)
	fmt.Println("other key  =", hex.EncodeToString(wrong.Sum(nil))[:16]+"...")

	section("4. Compare MACs with hmac.Equal (constant time)")
	fmt.Println("hmac.Equal(tag, tag)     =", hmac.Equal(tag, tag))
	bad := append([]byte(nil), tag...)
	bad[31] ^= 1
	fmt.Println("hmac.Equal(tag, flipped) =", hmac.Equal(tag, bad))
	upper := strings.ToUpper(hex.EncodeToString(tag))
	fmt.Println("hex strings, different case equal? ",
		hmac.Equal([]byte(upper), []byte(hex.EncodeToString(tag))))
	decoded, _ := hex.DecodeString(upper)
	fmt.Println("decode hex first, then compare:   ", hmac.Equal(decoded, tag))

	section("5. Webhook verification")
	secret := []byte("whsec_demo_only")
	now := time.Unix(1_765_600_000, 0)
	body := []byte(`{"event":"order.paid","id":42}`)
	ts, sig := sign(secret, now, body)
	fmt.Println("X-Timestamp:", ts)
	fmt.Println("X-Signature:", sig)

	cases := []struct {
		name string
		ts   string
		sig  string
		body []byte
		at   time.Time
	}{
		{"valid", ts, sig, body, now.Add(10 * time.Second)},
		{"tampered body", ts, sig, []byte(`{"event":"order.paid","id":43}`), now},
		{"replayed later", ts, sig, body, now.Add(10 * time.Minute)},
		{"bad hex", ts, "sha256=zz", body, now},
		{"missing prefix", ts, strings.TrimPrefix(sig, "sha256="), body, now},
	}
	for _, c := range cases {
		err := verify(secret, c.ts, c.sig, c.body, c.at, 5*time.Minute)
		if err == nil {
			fmt.Printf("%-15s -> OK\n", c.name)
		} else {
			fmt.Printf("%-15s -> rejected: %v\n", c.name, err)
		}
	}
}

var (
	errFormat    = errors.New("malformed signature header")
	errStale     = errors.New("timestamp outside tolerance")
	errSignature = errors.New("signature mismatch")
)

// sign returns the timestamp and signature headers for body. The timestamp is
// part of the signed message so an attacker cannot reuse an old signature with
// a new timestamp.
func sign(secret []byte, t time.Time, body []byte) (ts, sig string) {
	ts = strconv.FormatInt(t.Unix(), 10)
	return ts, "sha256=" + hex.EncodeToString(computeMAC(secret, ts, body))
}

func computeMAC(secret []byte, ts string, body []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(ts))
	m.Write([]byte{'.'})
	m.Write(body)
	return m.Sum(nil)
}

func verify(secret []byte, ts, sigHeader string, body []byte, now time.Time, tolerance time.Duration) error {
	hexSig, ok := strings.CutPrefix(sigHeader, "sha256=")
	if !ok {
		return errFormat
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil {
		return fmt.Errorf("%w: %v", errFormat, err)
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: %v", errFormat, err)
	}
	if d := now.Sub(time.Unix(sec, 0)); d > tolerance || d < -tolerance {
		return fmt.Errorf("%w (%v old)", errStale, d)
	}
	if !hmac.Equal(got, computeMAC(secret, ts, body)) {
		return errSignature
	}
	return nil
}

func section(title string) {
	fmt.Println()
	fmt.Println("==", title, "==")
}
