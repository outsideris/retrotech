// Package gatewaytest serves a fake llm-gateway on a unix socket, so tests
// exercise the real client and request bodies without spending subscription
// usage on the real gateway (llm-gateway docs/USAGE.md §9).
package gatewaytest

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/outsideris/retrotech/internal/llmgateway"
)

// Models is a /v1/models body shaped like the real gateway's on 2026-11-29:
// four tiers, a hidden and a denied model, and a codex model with no ultra.
const Models = `{
  "defaultTier": "standard",
  "providerOrder": ["claude", "codex"],
  "tiers": [
    {"id": "frontier", "label": "최상", "candidates": [
      {"provider": "claude", "family": "fable", "model": "claude-fable-5-2", "effort": "max", "limitedUntil": "2026-11-30T09:00:00+09:00"},
      {"provider": "claude", "family": "opus", "model": "claude-opus-5-5", "effort": "max"}]},
    {"id": "deep", "label": "최고", "candidates": [
      {"provider": "claude", "family": "opus", "model": "claude-opus-5-5", "effort": "xhigh"},
      {"provider": "codex", "family": "sol", "model": "gpt-6.2-sol", "effort": "xhigh"}]},
    {"id": "standard", "label": "일반", "candidates": [
      {"provider": "claude", "family": "opus", "model": "claude-opus-5-5", "effort": "high"},
      {"provider": "codex", "family": "sol", "model": "gpt-6.2-sol", "effort": "high"}]},
    {"id": "light", "label": "경량", "candidates": [
      {"provider": "claude", "family": "sonnet", "error": "이 Mac의 목록에 없습니다"},
      {"provider": "codex", "family": "terra", "model": "gpt-6.1-terra", "effort": "ultra"}]}
  ],
  "providers": [
    {"id": "claude", "cliVersion": "2.1.332", "models": [
      {"id": "claude-opus-5-5", "family": "opus", "displayName": "Opus 5.5", "efforts": ["low","medium","high","xhigh","max"], "visible": true, "allowed": true, "isDefault": true},
      {"id": "claude-fable-5-2", "family": "fable", "displayName": "Fable 5.2", "efforts": ["low","medium","high","xhigh","max"], "visible": true, "allowed": true},
      {"id": "claude-opus-5", "family": "opus", "displayName": "Opus 5", "efforts": ["low","medium","high","xhigh","max"], "visible": false, "allowed": true}]},
    {"id": "codex", "cliVersion": "0.172.0", "error": "목록을 다시 읽지 못했습니다", "models": [
      {"id": "gpt-6.2-sol", "family": "sol", "displayName": "GPT-6.2-Sol", "efforts": ["low","medium","high","xhigh","max","ultra"], "visible": true, "allowed": true},
      {"id": "gpt-6.1-terra", "family": "terra", "displayName": "GPT-6.1 Terra", "efforts": ["low","medium","high","xhigh","max","ultra"], "visible": true, "allowed": true, "isNew": true},
      {"id": "gpt-6.1-sol", "family": "sol", "displayName": "GPT-6.1-Sol", "efforts": ["low","high"], "visible": true, "allowed": true},
      {"id": "gpt-6-luna", "family": "luna", "displayName": "GPT-6-Luna", "efforts": ["low","medium","high","xhigh","max"], "visible": true, "allowed": false}]}
  ]
}`

// Server is a fake gateway. Reply decides each POST /v1/run answer; the
// default answers {"ok":true,"text":"OK"} as Opus 5.5 high.
type Server struct {
	Socket string
	Reply  func(req llmgateway.Request) (status int, body string)

	mu       sync.Mutex
	requests []llmgateway.Request
}

// New starts a fake gateway for the test. The socket lives under /tmp because
// a macOS socket path must stay under 104 bytes, which t.TempDir() can exceed.
func New(t testing.TB) *Server {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "lgw-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	s := &Server{Socket: filepath.Join(dir, "gw.sock")}
	ln, err := net.Listen("unix", s.Socket)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, Models)
	})
	mux.HandleFunc("POST /v1/run", func(w http.ResponseWriter, r *http.Request) {
		var req llmgateway.Request
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields() // the real gateway refuses unknown fields
		if err := dec.Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"ok":false,"error":{"code":"invalid_request","message":"`+err.Error()+`"}}`)
			return
		}
		s.mu.Lock()
		s.requests = append(s.requests, req)
		reply := s.Reply
		s.mu.Unlock()
		status, body := http.StatusOK, `{"ok":true,"provider":"claude","model":"claude-opus-5-5","effort":"high","tier":"standard","text":"OK","durationMs":1200,"usage":{"inputTokens":10,"outputTokens":2}}`
		if reply != nil {
			status, body = reply(req)
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return s
}

// Client returns a client for this fake.
func (s *Server) Client() *llmgateway.Client { return llmgateway.New(s.Socket) }

// Requests returns the POST /v1/run bodies received so far, in order.
func (s *Server) Requests() []llmgateway.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]llmgateway.Request(nil), s.requests...)
}

// Off returns a socket path nothing listens on, for "gateway is off" tests.
func Off(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "lgw-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "gw.sock")
}
