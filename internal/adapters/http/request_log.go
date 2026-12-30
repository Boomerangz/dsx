package httpapi

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// requestLog writes one line per API, MCP, and OAuth request: API lines carry
// response size, encoding, and duration; MCP/OAuth lines also note protocol
// details and error previews so failing clients leave a trace.
type requestLog struct {
	out  io.Writer
	next http.Handler
}

func isAuthOrMCP(path string) bool {
	return path == "/api/mcp" || strings.HasPrefix(path, "/oauth/") || strings.HasPrefix(path, "/.well-known/")
}

func isAPIRequest(r *http.Request) bool {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") || path == "/api/health" || path == "/api/ws" {
		return false
	}
	return r.Header.Get("Upgrade") == ""
}

func redactedTarget(u *url.URL) string {
	if u.RawQuery == "" {
		return u.Path
	}
	q := u.Query()
	if !q.Has("token") {
		return u.Path + "?" + u.RawQuery
	}
	q.Set("token", "[redacted]")
	return u.Path + "?" + q.Encode()
}

const (
	maxLoggedBodyBytes  = 64 << 10
	maxLoggedPreviewLen = 300
)

func (l *requestLog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	detailed := isAuthOrMCP(r.URL.Path)
	if !detailed && !isAPIRequest(r) {
		l.next.ServeHTTP(w, r)
		return
	}
	var rpc string
	if detailed && r.URL.Path == "/api/mcp" && r.Body != nil {
		// Best-effort peek for RPC method logging; downstream handler sees read errors.
		head, _ := io.ReadAll(io.LimitReader(r.Body, maxLoggedBodyBytes))
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(head), r.Body), r.Body}
		rpc = rpcMethods(head)
	}
	rec := &recorder{ResponseWriter: w, status: http.StatusOK, captureHead: detailed}
	start := time.Now()
	l.next.ServeHTTP(rec, r)
	dur := time.Since(start).Round(time.Millisecond)
	enc := cmp.Or(rec.Header().Get("Content-Encoding"), "-")
	if !detailed {
		_, _ = fmt.Fprintf(l.out, "http: %s %s %d %s bytes=%d enc=%s\n",
			r.Method, redactedTarget(r.URL), rec.status, dur, rec.bytes, enc)
		return
	}
	bearer := "no"
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		bearer = "yes"
	}
	line := fmt.Sprintf("http: %s %s %d %s bytes=%d enc=%s rpc=%s protocol=%s bearer=%s ua=%q",
		r.Method, r.URL.Path, rec.status, dur, rec.bytes, enc,
		cmp.Or(rpc, "-"), cmp.Or(r.Header.Get("Mcp-Protocol-Version"), "-"), bearer, r.Header.Get("User-Agent"))
	if rec.status >= 400 || bytes.Contains(rec.head, []byte(`"error"`)) {
		line += fmt.Sprintf(" reply=%q", strings.TrimSpace(string(rec.head)))
	}
	_, _ = fmt.Fprintln(l.out, line)
}

// rpcMethods names the JSON-RPC methods in a message or a batch.
func rpcMethods(body []byte) string {
	type msg struct {
		Method string `json:"method"`
	}
	var one msg
	if json.Unmarshal(body, &one) == nil {
		return one.Method
	}
	var batch []msg
	if json.Unmarshal(body, &batch) != nil {
		return ""
	}
	names := make([]string, 0, len(batch))
	for _, m := range batch {
		names = append(names, m.Method)
	}
	return strings.Join(names, ",")
}

// recorder keeps the status, byte count, and (for MCP/OAuth) the start of
// the reply; Unwrap lets the SDK still flush through http.ResponseController.
type recorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	head        []byte
	wrote       bool
	captureHead bool
}

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	if r.captureHead {
		if n := maxLoggedPreviewLen - len(r.head); n > 0 {
			r.head = append(r.head, b[:min(n, len(b))]...)
		}
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
