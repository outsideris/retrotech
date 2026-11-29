// Package assist runs RetroTech's AI calls — the editor's Assist prompt, its
// script analysis, and the research reader — through the llm-gateway on this
// Mac (internal/llmgateway). The gateway runs the Claude and Codex CLIs and owns
// the model list, login state, isolation, limits and error codes, so this
// package never starts a CLI. It builds the requests, turns the gateway's model
// list into the pickers' choices (catalog.go), and turns gateway errors into
// messages for people.
package assist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/outsideris/retrotech/internal/llmgateway"
)

// App is the name every request carries in the gateway's run log.
const App = "retrotech"

// Choice is how a request picks its model. By default it names a gateway tier
// (frontier/deep/standard/light), which chooses the model and effort and
// follows new versions. Picking "직접 선택" in the UI instead sends a model —
// the family from the catalog, so it too follows new versions — with an
// optional effort, and the provider that model belongs to.
type Choice struct {
	Tier     string `json:"tier,omitempty"`
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
}

// Validate checks the shape of a choice: a tier alone, or a model with an
// optional provider and effort. Whether the tier, model and effort exist is the
// gateway's call (invalid_request / model_unavailable), since its list is the
// only one.
func (c Choice) Validate() error {
	switch {
	case c.Tier != "" && (c.Model != "" || c.Effort != "" || c.Provider != ""):
		return errors.New("등급과 모델을 함께 고를 수 없습니다")
	case c.Tier == "" && c.Model == "":
		return errors.New("등급이나 모델을 고르세요")
	}
	return nil
}

// Call is one gateway request.
type Call struct {
	Feature    string // run log name: "run", "analyze", "research"
	Choice     Choice
	Prompt     string
	Web        string          // "", "read" or "search"
	Schema     json.RawMessage // structured output; the result is Response.JSON
	TimeoutSec int             // per candidate; the gateway caps it at 900
}

// Meta is the per-call telemetry the Assist trace shows: what actually
// answered, which may differ from what was asked for when a tier fell back.
type Meta struct {
	Provider     string `json:"provider,omitempty"`
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	Tier         string `json:"tier,omitempty"`
	DurationMs   int64  `json:"durationMs,omitempty"`
	InputTokens  int    `json:"inputTokens,omitempty"`
	OutputTokens int    `json:"outputTokens,omitempty"`
}

// ErrTimeout means the app gave up waiting. The gateway stops a CLI at
// TimeoutSec and answers with its own "timeout" error first; this backstop only
// fires if the gateway itself stops answering.
var ErrTimeout = errors.New("AI 응답이 제한 시간을 넘어 중단되었습니다")

// appGrace is how much longer than TimeoutSec the app waits. The gateway's own
// timeout error carries a better message, so the app must not hang up first.
const appGrace = time.Minute

// Run sends one call to the gateway and returns its answer with the telemetry.
// Cancelling ctx (the editor's request, the reader's cancel button) makes the
// gateway stop the CLI.
func Run(ctx context.Context, gw *llmgateway.Client, c Call) (*llmgateway.Response, Meta, error) {
	if err := c.Choice.Validate(); err != nil {
		return nil, Meta{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutSec)*time.Second+appGrace)
	defer cancel()
	res, err := gw.Run(ctx, llmgateway.Request{
		App:        App,
		Feature:    c.Feature,
		Provider:   c.Choice.Provider,
		Tier:       c.Choice.Tier,
		Model:      c.Choice.Model,
		Effort:     c.Choice.Effort,
		Prompt:     c.Prompt,
		Web:        c.Web,
		Schema:     c.Schema,
		TimeoutSec: c.TimeoutSec,
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, Meta{}, fmt.Errorf("%w (%d분)", ErrTimeout, int((time.Duration(c.TimeoutSec)*time.Second + appGrace).Minutes()))
		}
		return nil, Meta{}, err
	}
	meta := Meta{
		Provider:   res.Provider,
		Model:      res.Model,
		Effort:     res.Effort,
		Tier:       res.Tier,
		DurationMs: res.DurationMs,
	}
	if res.Usage != nil {
		meta.InputTokens, meta.OutputTokens = res.Usage.InputTokens, res.Usage.OutputTokens
	}
	return res, meta, nil
}

// RunText is Run for a plain-text answer.
func RunText(ctx context.Context, gw *llmgateway.Client, c Call) (string, Meta, error) {
	res, meta, err := Run(ctx, gw, c)
	if err != nil {
		return "", meta, err
	}
	text := strings.TrimSpace(res.Text)
	if text == "" {
		return "", meta, errors.New("AI가 빈 응답을 돌려주었습니다")
	}
	return text, meta, nil
}

// ErrorMessage is the sentence to show people for a failed call: the gateway's
// own Korean message and fix (hint), or how to start a gateway that is off.
func ErrorMessage(err error) string {
	var gerr *llmgateway.Error
	switch {
	case errors.Is(err, llmgateway.ErrNotRunning):
		return err.Error() + ". 터미널에서 llm-gateway check 명령으로 상태를 확인하세요."
	case errors.As(err, &gerr):
		if gerr.Hint != "" {
			return gerr.Message + " — " + gerr.Hint
		}
		return gerr.Message
	}
	return err.Error()
}

// HTTPStatus is the status the editor answers a failed call with: the
// gateway's own for its errors, 503 when it is off, 504 when the app timed out.
func HTTPStatus(err error) int {
	var gerr *llmgateway.Error
	switch {
	case errors.Is(err, llmgateway.ErrNotRunning):
		return http.StatusServiceUnavailable
	case errors.Is(err, ErrTimeout):
		return http.StatusGatewayTimeout
	case errors.As(err, &gerr) && gerr.Status >= 400:
		return gerr.Status
	}
	return http.StatusBadGateway
}
