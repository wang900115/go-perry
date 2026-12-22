// Digital signatures with crypto/ed25519.
//
// Run: go run .
package main

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

func main() {
	keySizes()
	rfc8032Vector()
	deterministic()
	tampering()
	signerInterface()
	contexts()
	pemRoundTrip()
	signedTokens()
	badKeyLength()
}

// 1. Key sizes and the layout of a PrivateKey.
func keySizes() {
	fmt.Println("== 1. keys ==")
	pub, priv, err := ed25519.GenerateKey(nil) // nil = secure random source
	if err != nil {
		panic(err)
	}
	fmt.Println("public key bytes: ", len(pub), "(PublicKeySize)")
	fmt.Println("private key bytes:", len(priv), "(PrivateKeySize = seed || public key)")
	fmt.Println("seed bytes:       ", len(priv.Seed()), "(SeedSize, RFC 8032 calls this the private key)")
	fmt.Println("priv[32:] == pub: ", bytes.Equal(priv[32:], pub))
	fmt.Println("rebuilt from seed:", priv.Equal(ed25519.NewKeyFromSeed(priv.Seed())))
	fmt.Println("signature bytes:  ", ed25519.SignatureSize)
}

// 2. Same seed -> same keys -> same signatures, on every machine.
func rfc8032Vector() {
	fmt.Println("\n== 2. RFC 8032 test vector 1 ==")
	seed, _ := hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	sig := ed25519.Sign(priv, []byte{}) // empty message
	fmt.Println("public key:", hex.EncodeToString(pub))
	fmt.Println("signature: ", hex.EncodeToString(sig[:16])+"...")
	fmt.Println("matches RFC:", hex.EncodeToString(sig) ==
		"e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b")
}

func demoKey(b byte) (ed25519.PublicKey, ed25519.PrivateKey) {
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{b}, ed25519.SeedSize))
	return priv.Public().(ed25519.PublicKey), priv
}

// 3. Ed25519 needs no random nonce: the nonce is derived from key + message.
func deterministic() {
	fmt.Println("\n== 3. deterministic signatures ==")
	_, priv := demoKey(1)
	a := ed25519.Sign(priv, []byte("transfer 100 to bob"))
	b := ed25519.Sign(priv, []byte("transfer 100 to bob"))
	c := ed25519.Sign(priv, []byte("transfer 900 to bob"))
	fmt.Println("same message, same signature:", bytes.Equal(a, b))
	fmt.Println("other message, other signature:", !bytes.Equal(a, c))
}

// 4. Any change to message, signature or key makes Verify fail.
func tampering() {
	fmt.Println("\n== 4. tampering ==")
	pub, priv := demoKey(1)
	otherPub, _ := demoKey(2)
	msg := []byte("transfer 100 to bob")
	sig := ed25519.Sign(priv, msg)

	badMsg := bytes.Clone(msg)
	badMsg[9] = '9'
	badSig := bytes.Clone(sig)
	badSig[0] ^= 1

	fmt.Println("original:        ", ed25519.Verify(pub, msg, sig))
	fmt.Println("changed message: ", ed25519.Verify(pub, badMsg, sig))
	fmt.Println("flipped sig bit: ", ed25519.Verify(pub, msg, badSig))
	fmt.Println("wrong public key:", ed25519.Verify(otherPub, msg, sig))
	fmt.Println("truncated sig:   ", ed25519.Verify(pub, msg, sig[:63]))
}

// 5. PrivateKey implements crypto.Signer; opts must be crypto.Hash(0).
func signerInterface() {
	fmt.Println("\n== 5. crypto.Signer ==")
	pub, priv := demoKey(1)
	var signer crypto.Signer = priv
	msg := []byte("hello")

	sig, err := signer.Sign(nil, msg, crypto.Hash(0))
	fmt.Println("Hash(0) (plain Ed25519):", err == nil && ed25519.Verify(pub, msg, sig))

	_, err = signer.Sign(nil, msg, crypto.SHA256)
	fmt.Println("SHA256 opts:", err)

	// Passing an already-hashed message with Hash(0) is "valid" but means
	// you signed the digest bytes, not the message.
	sum := sha512.Sum512(msg)
	sig, _ = signer.Sign(nil, sum[:], crypto.Hash(0))
	fmt.Println("verify digest-signature against message:", ed25519.Verify(pub, msg, sig))
}

// 6. Ed25519ctx and Ed25519ph via Options: domain separation.
func contexts() {
	fmt.Println("\n== 6. Options: ctx and ph ==")
	pub, priv := demoKey(1)
	msg := []byte(`{"amount":100}`)

	login := &ed25519.Options{Context: "login-v1"}
	sig, _ := priv.Sign(nil, msg, login)
	fmt.Println("verify with ctx login-v1:  ", ed25519.VerifyWithOptions(pub, msg, sig, login))
	fmt.Println("verify with ctx payment-v1:", ed25519.VerifyWithOptions(pub, msg, sig, &ed25519.Options{Context: "payment-v1"}))
	fmt.Println("plain Verify:              ", ed25519.Verify(pub, msg, sig))

	// Ed25519ph: you pass the SHA-512 digest, not the message.
	ph := &ed25519.Options{Hash: crypto.SHA512}
	sum := sha512.Sum512(msg)
	sig, _ = priv.Sign(nil, sum[:], ph)
	fmt.Println("ph verify digest:          ", ed25519.VerifyWithOptions(pub, sum[:], sig, ph))
	_, err := priv.Sign(nil, msg, ph) // 14 bytes, not a 64-byte digest
	fmt.Println("ph with raw message:       ", err)
}

// 7. Storing keys: PKCS#8 / PKIX DER in PEM blocks.
func pemRoundTrip() {
	fmt.Println("\n== 7. PEM (PKCS#8 / PKIX) ==")
	pub, priv := demoKey(1)

	privDER, _ := x509.MarshalPKCS8PrivateKey(priv)
	pubDER, _ := x509.MarshalPKIXPublicKey(pub)
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	fmt.Print(string(pubPEM))
	fmt.Println("private DER bytes:", len(privDER), "(only the 32-byte seed is stored)")

	block, _ := pem.Decode(privPEM)
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		panic(err)
	}
	parsed, ok := key.(ed25519.PrivateKey) // a value, not *ed25519.PrivateKey
	fmt.Println("parsed type:", fmt.Sprintf("%T", key), "ok:", ok, "equal:", parsed.Equal(priv))

	block, _ = pem.Decode(pubPEM)
	k2, _ := x509.ParsePKIXPublicKey(block.Bytes)
	fmt.Println("public equal:", pub.Equal(k2))
}

// 8. A tiny signed token: base64url(payload) "." base64url(sig).
// The verifier picks the key by key ID and verifies the exact received bytes.
var b64 = base64.RawURLEncoding

func signToken(priv ed25519.PrivateKey, kid string, payload []byte) string {
	head := kid + "." + b64.EncodeToString(payload)
	return head + "." + b64.EncodeToString(ed25519.Sign(priv, []byte(head)))
}

var errBadToken = errors.New("invalid token")

func verifyToken(keys map[string]ed25519.PublicKey, tok string) ([]byte, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errBadToken
	}
	pub, ok := keys[parts[0]]
	if !ok {
		return nil, fmt.Errorf("%w: unknown key id %q", errBadToken, parts[0])
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errBadToken
	}
	// Sign/verify the bytes as transmitted; never re-encode JSON before verifying.
	if !ed25519.Verify(pub, []byte(parts[0]+"."+parts[1]), sig) {
		return nil, errBadToken
	}
	return b64.DecodeString(parts[1])
}

func signedTokens() {
	fmt.Println("\n== 8. signed tokens with key IDs ==")
	pub1, priv1 := demoKey(1)
	pub2, priv2 := demoKey(2)
	keys := map[string]ed25519.PublicKey{"k1": pub1, "k2": pub2} // verifier holds only public keys

	tok := signToken(priv2, "k2", []byte(`{"sub":"perry","role":"user"}`))
	fmt.Println("token length:", len(tok))
	p, err := verifyToken(keys, tok)
	fmt.Printf("valid: %s %v\n", p, err)

	parts := strings.Split(tok, ".")
	forged := parts[0] + "." + b64.EncodeToString([]byte(`{"sub":"perry","role":"admin"}`)) + "." + parts[2]
	_, err = verifyToken(keys, forged)
	fmt.Println("role changed:", err)

	swapped := "k1." + parts[1] + "." + parts[2] // claim another key ID
	_, err = verifyToken(keys, swapped)
	fmt.Println("kid swapped: ", err)

	_, err = verifyToken(keys, signToken(priv1, "k9", []byte(`{}`)))
	fmt.Println("unknown kid: ", err)
}

// 9. Verify panics (it does not return false) on a wrong-length public key.
func badKeyLength() {
	fmt.Println("\n== 9. wrong key length ==")
	defer func() { fmt.Println("recovered:", recover()) }()
	short := ed25519.PublicKey(make([]byte, 31))
	ed25519.Verify(short, []byte("x"), make([]byte, 64))
}
