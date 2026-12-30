package httpapi

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorzygin/dsx/internal/domain"
)

func TestGzipJSONCompressesWhenAccepted(t *testing.T) {
	sessions := &fakeSessions{
		sessions: []domain.SessionSnapshot{
			{ID: "s1", Agent: domain.AgentClaude, Cwd: "/repo", Status: domain.StatusIdle, Title: strings.Repeat("session title ", 40)},
		},
	}
	h := NewServerWithGroups(AuthConfig{Token: testToken}, NewSessionsGroup(SessionsConfig{Sessions: sessions}))

	req := authed("GET", "/api/sessions", "")
	req.Header.Set("Accept-Encoding", "br, gzip;q=0.8")
	rec := do(h, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", got)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzipped body: %v", err)
	}
	var got []domain.SessionSnapshot
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got) != 1 || got[0].ID != "s1" {
		t.Fatalf("got = %+v, want s1", got)
	}
}

func TestGzipJSONRespectsSkipConditions(t *testing.T) {
	jsonHandler := gzipJSON(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plain":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("hello"))
		case "/preencoded":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "br")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		}
	}))

	for _, tc := range []struct {
		name   string
		method string
		path   string
		header map[string]string
		want   string
	}{
		{"no accept-encoding", "GET", "/json", nil, ""},
		{"q=0", "GET", "/json", map[string]string{"Accept-Encoding": "gzip;q=0"}, ""},
		{"substring notgzip", "GET", "/json", map[string]string{"Accept-Encoding": "notgzip"}, ""},
		{"head", "HEAD", "/json", map[string]string{"Accept-Encoding": "gzip"}, ""},
		{"websocket upgrade", "GET", "/json", map[string]string{"Accept-Encoding": "gzip", "Upgrade": "websocket"}, ""},
		{"range", "GET", "/json", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-10"}, ""},
		{"non-json", "GET", "/plain", map[string]string{"Accept-Encoding": "gzip"}, ""},
		{"already encoded", "GET", "/preencoded", map[string]string{"Accept-Encoding": "gzip"}, "br"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			for k, v := range tc.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			jsonHandler.ServeHTTP(rec, req)
			if got := rec.Header().Get("Content-Encoding"); got != tc.want {
				t.Fatalf("Content-Encoding = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGzipJSONUnwrapsResponseWriter(t *testing.T) {
	inner := httptest.NewRecorder()
	h := gzipJSON(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Fatalf("Flush through wrapper: %v", err)
		}
	}))
	req := httptest.NewRequest("GET", "/json", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	h.ServeHTTP(inner, req)
}
