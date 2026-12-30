package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/igorzygin/dsx/internal/domain"
)

func newLoggedServer(mcp http.Handler) (http.Handler, *bytes.Buffer) {
	var buf bytes.Buffer
	return NewServer(Config{Token: testToken, MCP: mcp, OAuth: &fakeOAuth{}, RequestLog: &buf}), &buf
}

func TestMCPRequestsAreLoggedWithoutTheirTokens(t *testing.T) {
	var got string
	srv, log := newLoggedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.WriteHeader(http.StatusAccepted)
	}))
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	req := httptest.NewRequest("POST", "/api/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer linked")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	req.Header.Set("User-Agent", "openai-mcp/1.0")
	do(srv, req)

	if got != body {
		t.Fatalf("the endpoint read %q", got)
	}
	line := log.String()
	for _, want := range []string{"POST /api/mcp 202", "rpc=tools/list", "protocol=2025-06-18", "bearer=yes", `ua="openai-mcp/1.0"`} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, "linked") {
		t.Fatalf("log leaks the token: %q", line)
	}
}

func TestRejectedMCPRequestsLogWhy(t *testing.T) {
	srv, log := newLoggedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"code":-32022,"message":"protocol version not supported"}}`, http.StatusBadRequest)
	}))
	req := httptest.NewRequest("POST", "/api/mcp", strings.NewReader(`[{"jsonrpc":"2.0","id":1,"method":"server/discover"}]`))
	req.Header.Set("Authorization", "Bearer linked")
	do(srv, req)
	do(srv, httptest.NewRequest("POST", "/api/mcp", nil))

	lines := log.String()
	for _, want := range []string{"rpc=server/discover", "400", "protocol version not supported", "POST /api/mcp 401", "bearer=no"} {
		if !strings.Contains(lines, want) {
			t.Errorf("log %q lacks %q", lines, want)
		}
	}
}

func TestAPIAccessLogsIncludeBytesDurationAndEncoding(t *testing.T) {
	var buf bytes.Buffer
	sessions := &fakeSessions{
		sessions: []domain.SessionSnapshot{
			{ID: "s1", Agent: domain.AgentClaude, Cwd: "/repo", Status: domain.StatusIdle, Title: strings.Repeat("hello ", 40)},
		},
	}
	srv := NewServerWithGroups(
		AuthConfig{Token: testToken, RequestLog: &buf},
		NewSessionsGroup(SessionsConfig{Sessions: sessions}),
	)

	req := authed("GET", "/api/sessions?topLevel=1", "")
	req.Header.Set("Accept-Encoding", "gzip")
	rec := do(srv, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	// Health, WS, and token-bearing queries must not leak or spam.
	do(srv, httptest.NewRequest("GET", "/api/health", nil))
	wsReq := authed("GET", "/api/terminals/t1/pty", "")
	wsReq.Header.Set("Upgrade", "websocket")
	do(srv, wsReq)
	tokReq := httptest.NewRequest("GET", "/api/sessions?token=supersecret", nil)
	do(srv, tokReq)

	lines := buf.String()
	wantBytes := "bytes=" + strconv.Itoa(rec.Body.Len())
	for _, want := range []string{"GET /api/sessions?topLevel=1 200", wantBytes, "enc=gzip"} {
		if !strings.Contains(lines, want) {
			t.Errorf("log %q lacks %q", lines, want)
		}
	}
	for _, forbidden := range []string{"/api/health", "/api/terminals/t1/pty", "supersecret"} {
		if strings.Contains(lines, forbidden) {
			t.Errorf("log %q should not contain %q", lines, forbidden)
		}
	}
}
