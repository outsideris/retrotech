package assist

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/outsideris/retrotech/internal/llmgateway"
	"github.com/outsideris/retrotech/internal/llmgateway/gatewaytest"
)

func TestChoiceValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    Choice
		ok   bool
	}{
		{"tier alone", Choice{Tier: "standard"}, true},
		{"model alone", Choice{Model: "opus"}, true},
		{"model with provider and effort", Choice{Provider: "codex", Model: "sol", Effort: "ultra"}, true},
		{"nothing", Choice{}, false},
		{"effort without a model", Choice{Effort: "high"}, false},
		{"provider without a model", Choice{Provider: "claude"}, false},
		{"tier and model", Choice{Tier: "deep", Model: "opus"}, false},
		{"tier and effort", Choice{Tier: "deep", Effort: "max"}, false},
		{"tier and provider", Choice{Tier: "deep", Provider: "claude"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.c.Validate(); (err == nil) != tc.ok {
				t.Errorf("Validate(%+v) = %v, want ok=%v", tc.c, err, tc.ok)
			}
		})
	}
}

// Run sends the RetroTech app name, the feature and the choice as the gateway
// documents them, and reports what actually answered.
func TestRunSendsTheRequestAndReportsWhatAnswered(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"claude","model":"claude-opus-5-5","effort":"max","tier":"frontier",
			"attempts":[{"provider":"claude","model":"claude-fable-5-2","effort":"max","code":"rate_limited","skipped":true}],
			"text":"  answer \n","durationMs":8123,"usage":{"inputTokens":1234,"outputTokens":567}}`
	}
	text, meta, err := RunText(t.Context(), gw.Client(), Call{Feature: "run", Choice: Choice{Tier: "frontier"}, Prompt: "hi", TimeoutSec: 180})
	if err != nil {
		t.Fatal(err)
	}
	if text != "answer" {
		t.Errorf("text = %q", text)
	}
	want := Meta{Provider: "claude", Model: "claude-opus-5-5", Effort: "max", Tier: "frontier", DurationMs: 8123, InputTokens: 1234, OutputTokens: 567}
	if meta != want {
		t.Errorf("meta = %+v, want %+v", meta, want)
	}
	reqs := gw.Requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %+v", reqs)
	}
	got := reqs[0]
	if got.App != "retrotech" || got.Feature != "run" || got.Tier != "frontier" || got.Model != "" || got.Effort != "" || got.Provider != "" || got.Prompt != "hi" || got.TimeoutSec != 180 || got.Web != "" {
		t.Errorf("request = %+v", got)
	}

	if _, _, err := RunText(t.Context(), gw.Client(), Call{Feature: "run", Choice: Choice{Provider: "codex", Model: "sol", Effort: "ultra"}, Prompt: "hi", TimeoutSec: 180}); err != nil {
		t.Fatal(err)
	}
	if got := gw.Requests()[1]; got.Provider != "codex" || got.Model != "sol" || got.Effort != "ultra" || got.Tier != "" {
		t.Errorf("direct request = %+v", got)
	}
}

// A malformed choice never reaches the gateway.
func TestRunRefusesAMalformedChoiceBeforeSending(t *testing.T) {
	gw := gatewaytest.New(t)
	if _, _, err := Run(t.Context(), gw.Client(), Call{Feature: "run", Choice: Choice{Tier: "deep", Model: "opus"}, Prompt: "hi"}); err == nil {
		t.Fatal("tier with a model was sent")
	}
	if n := len(gw.Requests()); n != 0 {
		t.Errorf("gateway received %d requests", n)
	}
}

func TestRunTextRefusesAnEmptyAnswer(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"codex","model":"gpt-6.2-sol","text":"  "}`
	}
	if _, _, err := RunText(t.Context(), gw.Client(), Call{Feature: "run", Choice: Choice{Tier: "standard"}, Prompt: "hi"}); err == nil {
		t.Fatal("empty answer accepted")
	}
}

// People see the gateway's own message and fix; the editor answers with the
// gateway's status, 503 when it is off, and 504 when the app gave up waiting.
func TestErrorsShowTheGatewaysMessage(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 429, `{"ok":false,"error":{"code":"rate_limited","message":"Claude 사용량 한도에 도달했습니다","hint":"11월 30일 09:00 이후에 다시 시도하세요.","resetsAt":"2026-11-30T09:00:00+09:00"}}`
	}
	_, _, err := Run(t.Context(), gw.Client(), Call{Feature: "run", Choice: Choice{Tier: "standard"}, Prompt: "hi"})
	var gerr *llmgateway.Error
	if !errors.As(err, &gerr) || gerr.Code != "rate_limited" {
		t.Fatalf("err = %v", err)
	}
	if got := ErrorMessage(err); got != "Claude 사용량 한도에 도달했습니다 — 11월 30일 09:00 이후에 다시 시도하세요." {
		t.Errorf("message = %q", got)
	}
	if got := HTTPStatus(err); got != http.StatusTooManyRequests {
		t.Errorf("status = %d", got)
	}

	_, _, err = Run(t.Context(), llmgateway.New(gatewaytest.Off(t)), Call{Feature: "run", Choice: Choice{Tier: "standard"}, Prompt: "hi"})
	if !errors.Is(err, llmgateway.ErrNotRunning) {
		t.Fatalf("off gateway: %v", err)
	}
	if got := ErrorMessage(err); !strings.Contains(got, "llm-gateway가 실행 중이 아닙니다") || !strings.Contains(got, "llm-gateway check") {
		t.Errorf("off message = %q", got)
	}
	if got := HTTPStatus(err); got != http.StatusServiceUnavailable {
		t.Errorf("off status = %d", got)
	}

	if got := HTTPStatus(ErrTimeout); got != http.StatusGatewayTimeout {
		t.Errorf("timeout status = %d", got)
	}
	if got := HTTPStatus(errors.New("boom")); got != http.StatusBadGateway {
		t.Errorf("other status = %d", got)
	}
}

// Cancelling the caller's context (the reader's cancel button, a closed
// editor request) ends the call instead of waiting for the gateway.
func TestRunStopsWhenTheCallerCancels(t *testing.T) {
	gw := gatewaytest.New(t)
	release := make(chan struct{})
	defer close(release)
	gw.Reply = func(llmgateway.Request) (int, string) { <-release; return 200, `{"ok":true,"text":"late"}` }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, _, err := Run(ctx, gw.Client(), Call{Feature: "run", Choice: Choice{Tier: "standard"}, Prompt: "hi"})
		done <- err
	}()
	for len(gw.Requests()) == 0 {
		select {
		case err := <-done:
			t.Fatalf("returned before the gateway answered: %v", err)
		default:
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestRunResearchAsksForWebSearchAndTheSchema(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"codex","model":"gpt-6.2-sol","effort":"xhigh","tier":"deep","text":"","json":{"title":"T"}}`
	}
	schema := `{"type":"object","additionalProperties":false,"required":["title"],"properties":{"title":{"type":"string"}}}`
	out, meta, err := RunResearch(t.Context(), gw.Client(), "Question", Choice{Tier: "deep"}, schema)
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"title":"T"}` || meta.Model != "gpt-6.2-sol" || meta.Effort != "xhigh" {
		t.Errorf("out = %s, meta = %+v", out, meta)
	}
	got := gw.Requests()[0]
	if got.Feature != "research" || got.Web != "search" || got.TimeoutSec != ResearchTimeoutSec || got.Tier != "deep" || got.Prompt != "Question" || string(got.Schema) != schema {
		t.Errorf("request = %+v (schema %s)", got, got.Schema)
	}

	gw.Reply = func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"claude","model":"claude-opus-5-5","text":"prose"}`
	}
	if _, _, err := RunResearch(t.Context(), gw.Client(), "Q", Choice{Tier: "deep"}, schema); err == nil {
		t.Error("an answer without structured JSON was accepted")
	}
}

func TestAnalyzeScriptUsesTheAnalyzeFeatureAndLimit(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"claude","model":"claude-opus-5-5","effort":"xhigh","tier":"deep","text":"{\"title\":\"Episode 2i Subversion\",\"id\":\"2i\",\"description\":\"요약.\",\"references\":[{\"title\":\"Subversion\",\"url\":\"https://subversion.apache.org\"}]}"}`
	}
	sm, meta, err := AnalyzeScript(t.Context(), gw.Client(), Choice{Tier: "deep"}, "# Episode 2i Subversion\n\n[SVN](https://subversion.apache.org)\n")
	if err != nil {
		t.Fatal(err)
	}
	if sm.Title != "2i Subversion" || sm.ID != "2i" || len(sm.References) != 1 || sm.References[0].Title != "Subversion" || meta.Tier != "deep" {
		t.Errorf("meta = %+v / %+v", sm, meta)
	}
	if got := gw.Requests()[0]; got.Feature != "analyze" || got.TimeoutSec != AnalyzeTimeoutSec || got.Tier != "deep" || !strings.Contains(got.Prompt, "https://subversion.apache.org") {
		t.Errorf("request = %+v", got)
	}
}
