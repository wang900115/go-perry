# crypto_hmac

Hashing with `crypto/sha256` and message authentication with `crypto/hmac`.

- `sha256.Sum256(b)` returns a `[32]byte`; `sha256.New()` returns a streaming `hash.Hash` (an `io.Writer` whose `Write` never fails).
- `h.Sum(b)` **appends** the digest to `b` and does not reset the state; call `Reset` to reuse.
- A plain hash proves nothing about who sent a message. HMAC mixes in a secret key: `hmac.New(sha256.New, key)` (pass the constructor).
- Never write your own `sha256(key || msg)`: SHA-256 is vulnerable to length-extension attacks. HMAC is not.
- Compare MACs with `hmac.Equal` (constant time), never `==` or `bytes.Equal`. Decode hex/base64 first; do not compare encoded strings.
- Webhook pattern: sign `timestamp + "." + body`, reject stale timestamps, verify the raw body bytes.
- A `hash.Hash` is not safe for concurrent use: create one per message or goroutine.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
