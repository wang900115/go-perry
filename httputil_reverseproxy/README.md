# httputil_reverseproxy

Reverse proxies with `net/http/httputil.ReverseProxy`, all in-process with `httptest` (no external services).

- A `ReverseProxy` is an `http.Handler`: it clones the inbound request, rewrites it, sends it with `Transport`, and copies the response back.
- `NewSingleHostReverseProxy` still uses the deprecated `Director`: it joins the path, does **not** rewrite `Host`, and keeps (appends to) client-supplied `X-Forwarded-For`.
- `Rewrite` (Go 1.20) gets a `ProxyRequest{In, Out}`; client `Forwarded`/`X-Forwarded-*` headers are already removed from `Out`, and hop-by-hop headers are removed **before** it runs.
- `ProxyRequest.SetURL` sets scheme/host/joined path and clears `Out.Host` (so the backend sees its own host); `SetXForwarded` sets fresh `X-Forwarded-For/Host/Proto`.
- With `Director`, a client can list a header in `Connection: X-Internal-Auth` and the proxy strips the header your `Director` just added.
- Path joining: target `/api` + inbound `/` becomes `/api/` (trailing slash).
- `ModifyResponse` edits the backend response (keep `Content-Length` consistent); returning an error calls `ErrorHandler`.
- Backend unreachable: default is an empty `502` plus a log line on `ErrorLog`; a custom `ErrorHandler` can return `503` + `Retry-After`.
- `text/event-stream` and unknown-length (`ContentLength == -1`) responses are flushed on every write regardless of `FlushInterval`.

```bash
go run .
```

See [LESSON.md](LESSON.md) for the full lesson.
