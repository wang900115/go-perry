// Reverse proxies with net/http/httputil.ReverseProxy.
//
// Everything runs in-process on 127.0.0.1 with httptest servers, so no
// external service is needed and it runs the same on Windows, macOS and Linux.
// Ports are random, so the output never prints them: it compares hosts instead.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// backend echoes what it received, so we can see what the proxy changed.
func echoBackend() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "path=%s query=%s\n", r.URL.Path, r.URL.RawQuery)
		fmt.Fprintf(w, "host=%s\n", r.Host)
		fmt.Fprintf(w, "xff=%q xfh=%q xfp=%q\n",
			r.Header.Get("X-Forwarded-For"),
			r.Header.Get("X-Forwarded-Host"),
			r.Header.Get("X-Forwarded-Proto"))
		fmt.Fprintf(w, "x-internal-auth=%q\n", r.Header.Get("X-Internal-Auth"))
	}))
}

// get sends a GET through the proxy with extra request headers.
func get(rawURL string, headers map[string]string) (*http.Response, string) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		log.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal(err)
	}
	return resp, string(body)
}

// show prints the echoed body, replacing random host:port values with names.
func show(body string, names map[string]string) {
	for line := range strings.Lines(body) {
		for hostport, name := range names {
			line = strings.ReplaceAll(line, hostport, name)
		}
		fmt.Print("  ", line)
	}
}

func hostOf(s *httptest.Server) string {
	u, _ := url.Parse(s.URL)
	return u.Host
}

func main() {
	backend := echoBackend()
	defer backend.Close()
	target, _ := url.Parse(backend.URL + "/api")

	// ---------------------------------------------------------------
	fmt.Println("== 1. NewSingleHostReverseProxy (legacy Director) ==")
	legacy := httptest.NewServer(httputil.NewSingleHostReverseProxy(target))
	defer legacy.Close()
	names := map[string]string{hostOf(backend): "<backend>", hostOf(legacy): "<proxy>"}

	_, body := get(legacy.URL+"/users?id=7", map[string]string{
		"X-Forwarded-For": "6.6.6.6", // spoofed by the client
	})
	show(body, names)
	fmt.Println("  -> path joined to /api/users, Host NOT rewritten, spoofed XFF kept and appended to")

	// ---------------------------------------------------------------
	fmt.Println("\n== 2. Rewrite + SetURL + SetXForwarded ==")
	modern := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target) // scheme, host, joined path; Out.Host = "" -> backend host
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Internal-Auth", "secret-from-proxy")
		},
	})
	defer modern.Close()
	names[hostOf(modern)] = "<proxy>"

	_, body = get(modern.URL+"/users?id=7", map[string]string{
		"X-Forwarded-For": "6.6.6.6",
	})
	show(body, names)
	fmt.Println("  -> client XFF dropped before Rewrite, Host is the backend, XFH is the proxy")

	// ---------------------------------------------------------------
	fmt.Println("\n== 3. Connection header strips headers set by Director ==")
	withDirector := httptest.NewServer(&httputil.ReverseProxy{
		Director: func(r *http.Request) {
			r.URL.Scheme = target.Scheme
			r.URL.Host = target.Host
			r.Header.Set("X-Internal-Auth", "secret-from-proxy")
		},
	})
	defer withDirector.Close()
	names[hostOf(withDirector)] = "<proxy>"

	evil := map[string]string{"Connection": "X-Internal-Auth"}
	_, body = get(withDirector.URL+"/", evil)
	fmt.Println("  Director:")
	show(lineWith(body, "x-internal-auth"), names)
	_, body = get(modern.URL+"/", evil)
	fmt.Println("  Rewrite:")
	show(lineWith(body, "x-internal-auth"), names)

	// ---------------------------------------------------------------
	fmt.Println("\n== 4. SetURL path joining ==")
	for _, base := range []string{"", "/api", "/api/"} {
		for _, in := range []string{"/", "/v1/items"} {
			tu, _ := url.Parse("http://backend.internal" + base)
			out := &http.Request{URL: &url.URL{Path: in}, Header: http.Header{}}
			pr := &httputil.ProxyRequest{In: out.Clone(out.Context()), Out: out}
			pr.SetURL(tu)
			fmt.Printf("  target %-7q + %-11q -> %s\n", base, in, pr.Out.URL.Path)
		}
	}

	// ---------------------------------------------------------------
	fmt.Println("\n== 5. ModifyResponse: edit headers and body ==")
	upper := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) { pr.SetURL(target) },
		ModifyResponse: func(resp *http.Response) error {
			if resp.Request.URL.Query().Get("fail") == "1" {
				return errors.New("policy: response rejected")
			}
			b, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				return err
			}
			b = []byte(strings.ToUpper(string(b)))
			resp.Body = io.NopCloser(strings.NewReader(string(b)))
			resp.ContentLength = int64(len(b))
			resp.Header.Set("Content-Length", strconv.Itoa(len(b)))
			resp.Header.Set("X-Proxied-By", "go-perry")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "proxy error: "+err.Error(), http.StatusBadGateway)
		},
	})
	defer upper.Close()
	resp, body := get(upper.URL+"/x", nil)
	fmt.Printf("  status=%d X-Proxied-By=%s\n", resp.StatusCode, resp.Header.Get("X-Proxied-By"))
	fmt.Print("  ", firstLine(body))
	resp, body = get(upper.URL+"/x?fail=1", nil)
	fmt.Printf("  status=%d body=%s", resp.StatusCode, body)

	// ---------------------------------------------------------------
	fmt.Println("\n== 6. Backend down: default 502 vs custom ErrorHandler ==")
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL, _ := url.Parse(dead.URL)
	dead.Close() // nothing listens there any more

	quiet := log.New(io.Discard, "", 0) // default handler logs "http: proxy error: ..."
	def := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite:  func(pr *httputil.ProxyRequest) { pr.SetURL(deadURL) },
		ErrorLog: quiet,
	})
	defer def.Close()
	resp, body = get(def.URL+"/", nil)
	fmt.Printf("  default: status=%d body=%q\n", resp.StatusCode, body)

	custom := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) { pr.SetURL(deadURL) },
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, `{"error":"upstream unavailable"}`)
		},
	})
	defer custom.Close()
	resp, body = get(custom.URL+"/", nil)
	fmt.Printf("  custom:  status=%d retry-after=%s body=%s\n",
		resp.StatusCode, resp.Header.Get("Retry-After"), body)

	// ---------------------------------------------------------------
	fmt.Println("\n== 7. Streaming (Server-Sent Events) is flushed immediately ==")
	release := make(chan struct{})
	sse := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		<-release // hold the response open until the client saw "first"
		fmt.Fprint(w, "data: second\n\n")
	}))
	defer sse.Close()
	sseTarget, _ := url.Parse(sse.URL)
	sseProxy := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) { pr.SetURL(sseTarget) },
		// FlushInterval is 0, but text/event-stream overrides it to "flush every write".
	})
	defer sseProxy.Close()

	sresp, err := http.Get(sseProxy.URL)
	if err != nil {
		log.Fatal(err)
	}
	defer sresp.Body.Close()
	sc := bufio.NewScanner(sresp.Body)
	got := make(chan string)
	go func() {
		for sc.Scan() {
			if t := sc.Text(); t != "" {
				got <- t
			}
		}
		close(got)
	}()
	select {
	case ev := <-got:
		fmt.Println("  received before backend finished:", ev)
	case <-time.After(2 * time.Second):
		fmt.Println("  timed out: proxy buffered the stream")
	}
	close(release)
	fmt.Println("  then:", <-got)
}

func lineWith(body, prefix string) string {
	for line := range strings.Lines(body) {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return "(missing)\n"
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line + "\n"
}
