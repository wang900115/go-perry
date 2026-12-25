# net/http/httputil: Reverse Proxies with ReverseProxy

> Go version used: `go1.27.5` (the module declares `go 1.26.3`). `ReverseProxy` exists since Go 1.0; `Rewrite`, `ProxyRequest`, `SetURL` and `SetXForwarded` were added in Go 1.20, and `Director` is marked deprecated in the current docs. The example also uses `strings.Lines` (Go 1.24).

## Why learn this

- **API gateways and BFFs**: one public entry point that routes `/api/*` to service A and `/auth/*` to service B.
- **Dev servers**: proxy `/api` to a Go backend while a frontend dev server serves the UI.
- **Sidecars and middleware**: add authentication, headers, logging or response rewriting in front of a service you do not own.
- **Blue/green and canary routing**: choose the upstream per request.

The previous networking topics covered the server side (`http_servemux`) and URLs (`net_url`). A reverse proxy is both a server and a client at once, and most of its bugs are about **which headers you trust**.

Docs: https://pkg.go.dev/net/http/httputil#ReverseProxy · https://pkg.go.dev/net/http/httputil#ProxyRequest · https://pkg.go.dev/net/http/httputil#NewSingleHostReverseProxy · Hop-by-hop headers: RFC 9110 section 7.6.1 (https://www.rfc-editor.org/rfc/rfc9110#section-7.6.1)

## Core concepts

### 1. A ReverseProxy is just an `http.Handler`

`ServeHTTP` does, in order (from `src/net/http/httputil/reverseproxy.go`):

1. Clone the inbound request into `outreq` (same context, same body).
2. With `Director`: call it, then remove hop-by-hop headers and append the client IP to `X-Forwarded-For`.
   With `Rewrite`: remove hop-by-hop headers, remove `Forwarded`/`X-Forwarded-*`, drop unparsable query params, **then** call `Rewrite(&ProxyRequest{In, Out})`.
3. Send `outreq` with `Transport` (default `http.DefaultTransport`, which pools connections).
4. Run `ModifyResponse`, copy headers (minus hop-by-hop), status, body (flushing as configured), then trailers.
5. On a transport error or a `ModifyResponse` error, call `ErrorHandler` (default: log to `ErrorLog` and reply with an empty `502 Bad Gateway`).

Exactly one of `Director` and `Rewrite` must be set; otherwise every request fails through `ErrorHandler`.

### 2. `NewSingleHostReverseProxy` = legacy `Director`

```go
proxy := httputil.NewSingleHostReverseProxy(target) // target = http://backend/api
```

- Joins paths: `/users` becomes `/api/users`, and query strings are concatenated.
- Does **not** rewrite the `Host` header: the backend sees the proxy's host. Backends that do virtual hosting, or TLS/SNI upstreams like a CDN, will reject or misroute this.
- Keeps client-sent `X-Forwarded-For` and appends the real IP: `"6.6.6.6, 127.0.0.1"`. If the backend trusts the first entry, any client can spoof its IP.

### 3. `Rewrite` with `ProxyRequest`

```go
proxy := &httputil.ReverseProxy{
    Rewrite: func(pr *httputil.ProxyRequest) {
        pr.SetURL(target)   // scheme, host, joined path; Out.Host = "" -> backend host
        pr.SetXForwarded()  // fresh X-Forwarded-For/Host/Proto
        pr.Out.Header.Set("X-Internal-Auth", "...")
    },
}
```

- `pr.In` is the inbound request: read only. `pr.Out` is what will be sent.
- `SetURL` sets `Out.Host = ""`, so `net/http` uses `Out.URL.Host` as the Host header. To keep the original Host (old behavior), add `pr.Out.Host = pr.In.Host`.
- `SetXForwarded` sets `X-Forwarded-For` to the client IP (from `In.RemoteAddr`), `X-Forwarded-Host` to `In.Host`, and `X-Forwarded-Proto` to `http` or `https` (from `In.TLS`). If you sit behind another trusted proxy, copy the old value first: `pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]`.

### 4. Hop-by-hop headers and the `Connection` trick

Headers like `Connection`, `Keep-Alive`, `Te`, `Trailer`, `Transfer-Encoding`, `Upgrade`, `Proxy-Authorization` describe one TCP hop and must not be forwarded. RFC 9110 also says any header **named inside `Connection`** is hop-by-hop. So a client sending `Connection: X-Internal-Auth` asks the proxy to delete `X-Internal-Auth`.

With `Director` the deletion happens **after** your function runs, so the header you added is gone. With `Rewrite` the deletion happens **before**, so your header survives. This is the main security reason `Director` is deprecated.

### 5. `ModifyResponse` and `ErrorHandler`

- `ModifyResponse(*http.Response) error` runs before anything is written to the client. You can change headers, status or the body. If you replace the body, also fix `resp.ContentLength` and the `Content-Length` header (or delete the header).
- Returning an error from `ModifyResponse` sends that error to `ErrorHandler`.
- `ErrorHandler` is not called for errors that happen while copying the body (after the status line was sent). In that case, when running under an `http.Server`, the proxy panics with `http.ErrAbortHandler` to abort the connection; the server recovers it silently.

### 6. Streaming and `FlushInterval`

The proxy copies the body with `io.CopyBuffer`. By default (`FlushInterval == 0`) it does not flush periodically, **but** it flushes after every write when the response is `text/event-stream` or has unknown length (`ContentLength == -1`, e.g. chunked). Set `FlushInterval: -1` to force immediate flushing for other cases (e.g. a known-length long poll).

## Full example (`httputil_reverseproxy/main.go`)

See [main.go](main.go). It starts an echo backend and several proxies with `httptest.NewServer`, so it runs offline on any OS. Random ports are replaced with `<proxy>` / `<backend>` in the output.

## Expected output

Verified with `go run .` on `go1.27.5`; repeated runs give identical output.

```text
== 1. NewSingleHostReverseProxy (legacy Director) ==
  path=/api/users query=id=7
  host=<proxy>
  xff="6.6.6.6, 127.0.0.1" xfh="" xfp=""
  x-internal-auth=""
  -> path joined to /api/users, Host NOT rewritten, spoofed XFF kept and appended to

== 2. Rewrite + SetURL + SetXForwarded ==
  path=/api/users query=id=7
  host=<backend>
  xff="127.0.0.1" xfh="<proxy>" xfp="http"
  x-internal-auth="secret-from-proxy"
  -> client XFF dropped before Rewrite, Host is the backend, XFH is the proxy

== 3. Connection header strips headers set by Director ==
  Director:
  x-internal-auth=""
  Rewrite:
  x-internal-auth="secret-from-proxy"

== 4. SetURL path joining ==
  target ""      + "/"         -> /
  target ""      + "/v1/items" -> /v1/items
  target "/api"  + "/"         -> /api/
  target "/api"  + "/v1/items" -> /api/v1/items
  target "/api/" + "/"         -> /api/
  target "/api/" + "/v1/items" -> /api/v1/items

== 5. ModifyResponse: edit headers and body ==
  status=200 X-Proxied-By=go-perry
  PATH=/API/X QUERY=
  status=502 body=proxy error: policy: response rejected

== 6. Backend down: default 502 vs custom ErrorHandler ==
  default: status=502 body=""
  custom:  status=503 retry-after=5 body={"error":"upstream unavailable"}

== 7. Streaming (Server-Sent Events) is flushed immediately ==
  received before backend finished: data: first
  then: data: second
```

## Common pitfalls

1. **Trusting `X-Forwarded-For` from `NewSingleHostReverseProxy` / `Director`.** Client-supplied values are kept and the real IP is appended at the end. Use `Rewrite` + `SetXForwarded`, or, on the backend, only trust entries added by proxies you control (read from the right).
2. **Host header surprises.** `NewSingleHostReverseProxy` forwards the proxy's Host; `SetURL` forwards the backend's Host. Pick deliberately: virtual-hosted or HTTPS upstreams usually need the backend host; apps that build absolute URLs may need `X-Forwarded-Host` or the original Host.
3. **Mounting under a prefix.** `SetURL` only joins paths; it never strips. Mounting the proxy at `mux.Handle("/svc/", proxy)` forwards `/svc/users` as `/api/svc/users`. Strip the prefix yourself (`http.StripPrefix`, or edit `pr.Out.URL.Path` / `RawPath`). Also note `/api` + `/` = `/api/`, which a strict backend route may not match.

## Exercise (no answer given)

Build a tiny **path-based gateway** in one `main.go`, using only the standard library and `httptest`:

1. Start two backends, `users` and `orders`, each replying with its name and the path it received.
2. One proxy routes `/users/...` to the first and `/orders/...` to the second, **stripping** the prefix (backend sees `/42`, not `/users/42`), and returns `404` for anything else.
3. Add a request ID: if the client did not send `X-Request-Id`, generate one; forward it to the backend and copy it into the response with `ModifyResponse`.
4. Stop the `orders` backend halfway through and make the gateway answer `503` with a JSON body and `Retry-After: 5`, while `/users` keeps working.
5. Bonus: round-robin `/users` between two backend instances, and explain why you should share one `Transport` instead of creating one per request.

## Suggested directory

`httputil_reverseproxy/`
