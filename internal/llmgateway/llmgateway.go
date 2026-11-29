// Package llmgateway calls the llm-gateway running on this machine.
// Copied from llm-gateway docs/USAGE.md (commit 143bd27, 2026-11-29); the API
// is in docs/ARCHITECTURE.md. Keep it a verbatim copy: RetroTech's own logic
// lives in internal/editor/assist.
package llmgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ErrNotRunning means nothing listens on the gateway socket.
var ErrNotRunning = errors.New("llm-gateway가 실행 중이 아닙니다")

// Request is the body of POST /v1/run. With neither Tier nor Model the
// gateway uses its default tier.
type Request struct {
	App        string          `json:"app"`
	Feature    string          `json:"feature"`
	Provider   string          `json:"provider,omitempty"`
	Tier       string          `json:"tier,omitempty"`
	Model      string          `json:"model,omitempty"`
	Effort     string          `json:"effort,omitempty"`
	System     string          `json:"system,omitempty"`
	Prompt     string          `json:"prompt"`
	Images     []string        `json:"images,omitempty"`
	Web        string          `json:"web,omitempty"`
	Schema     json.RawMessage `json:"schema,omitempty"`
	TimeoutSec int             `json:"timeoutSec,omitempty"`
}

// The response types need no tags: encoding/json matches their field
// names to the JSON keys regardless of case.

// Response is a successful run. Provider, Model and Effort are those of
// the candidate that answered.
type Response struct {
	Provider, Model, Effort, Tier string
	Attempts                      []Attempt
	Text                          string
	JSON                          json.RawMessage
	Usage                         *struct{ InputTokens, OutputTokens, CacheReadTokens int }
	DurationMs                    int64
	CLIVersion                    string
}

// Attempt is a candidate that failed or was skipped.
type Attempt struct {
	Provider, Model, Effort, Code, Message string
	ResetsAt                               *time.Time
	Skipped                                bool
}

// Error is a gateway error. Branch on Code; show Message and Hint to people.
type Error struct {
	Status              int `json:"-"`
	Code, Message, Hint string
	ResetsAt            *time.Time
	Attempts            []Attempt
}

func (e *Error) Error() string {
	if e.Hint != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Hint)
	}
	return e.Code + ": " + e.Message
}

// Models is the body of GET /v1/models.
type Models struct {
	DefaultTier string
	Tiers       []struct {
		ID, Label  string
		Candidates []struct {
			Provider, Family, Model, Effort, Error string
			LimitedUntil                           *time.Time
		}
	}
	Providers []struct {
		ID, CLIVersion, Error string
		Models                []Model
	}
}

// Model is one model. Offer only models that are Visible and Allowed, and
// send Family as Request.Model to follow new versions.
type Model struct {
	ID, Family, DisplayName            string
	Efforts, Inputs                    []string
	IsDefault, Visible, Allowed, IsNew bool
}

// Client talks to one gateway socket.
type Client struct {
	socket string
	http   *http.Client
}

// New returns a client for socket. Empty means LLM_GATEWAY_SOCKET, then the
// default path.
func New(socket string) *Client {
	if socket == "" {
		socket = os.Getenv("LLM_GATEWAY_SOCKET")
	}
	if socket == "" {
		home, _ := os.UserHomeDir()
		socket = filepath.Join(home, ".local", "state", "llm-gateway", "gateway.sock")
	}
	var d net.Dialer
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return d.DialContext(ctx, "unix", socket)
	}}
	return &Client{socket: socket, http: &http.Client{Transport: tr}}
}

// Run calls POST /v1/run. Cancelling ctx makes the gateway stop the CLI.
func (c *Client) Run(ctx context.Context, req Request) (*Response, error) {
	var out Response
	if err := c.do(ctx, http.MethodPost, "/v1/run", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Models calls GET /v1/models.
func (c *Client) Models(ctx context.Context) (*Models, error) {
	var out Models
	if err := c.do(ctx, http.MethodGet, "/v1/models", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://llm-gateway"+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
			return fmt.Errorf("%w (%s)", ErrNotRunning, c.socket)
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		var e struct{ Error *Error }
		if json.NewDecoder(res.Body).Decode(&e) == nil && e.Error != nil {
			e.Error.Status = res.StatusCode
			return e.Error
		}
		return fmt.Errorf("llm-gateway: HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
