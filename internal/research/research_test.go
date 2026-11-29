package research

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/outsideris/retrotech/internal/editor/assist"
	"github.com/outsideris/retrotech/internal/llmgateway"
	"github.com/outsideris/retrotech/internal/llmgateway/gatewaytest"
)

const testOrigin = "http://127.0.0.1:49327"

func fixture(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	skill := t.TempDir()
	os.Mkdir(filepath.Join(skill, "references"), 0755)
	for path, content := range map[string]string{filepath.Join(dir, "index.html"): `<!doctype html><html><head><title>Story</title></head><body><article class="prose"><p>Opening.</p><section id="chapter-01"><h2>One</h2><p>Original one.</p><p>Original two.</p></section></article></body></html>`, filepath.Join(dir, "research.md"): "Opening.\n\n## One\n\nOriginal one.\n\nOriginal two.\n", filepath.Join(skill, "SKILL.md"): "---\nname: test\ndescription: Test skill\n---\n\nOriginal guidance.\n"} {
		if e := os.WriteFile(path, []byte(content), 0644); e != nil {
			t.Fatal(e)
		}
	}
	s, e := NewStore(dir, skill, testOrigin)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func result() *Result {
	return &Result{Title: "A follow-up", Answer: "Summary", Status: "verified", Paragraphs: []Paragraph{{Text: "The evidence <script>alert(1)</script> is explicit.", SourceIDs: []string{"S1"}}}, Sources: []Source{{ID: "S1", Title: "Original record", URL: "https://example.org/primary?x=1&y=2", Author: "A", Date: "2005-01-01", Locator: "Second paragraph", Supports: "Exact supported claim", Kind: "contemporary primary source"}}, Learning: Learning{Gap: "The original story lacked migration costs.", Rule: "Check migration costs when a new tool replaces an earlier one."}}
}
func completed(s *Store) *Job {
	j := &Job{ID: "abc123", Request: Request{AnchorID: s.Anchors[1].ID, Question: "What happened?", Provider: "codex", Model: "gpt-6.1-sol", Effort: "high"}, ChapterID: s.Anchors[1].ChapterID, CreatedAt: now(), UpdatedAt: now(), Status: "completed", Result: result()}
	s.State.Jobs = append(s.State.Jobs, j)
	return j
}
func TestAnchoredPersistenceAndVisibility(t *testing.T) {
	s := fixture(t)
	if len(s.Anchors) != 3 || s.Anchors[1].ChapterID != "chapter-01" {
		t.Fatal(s.Anchors)
	}
	j := completed(s)
	j.Result.Correction = true
	if e := s.saveLocked(true); e != nil {
		t.Fatal(e)
	}
	h, _ := os.ReadFile(filepath.Join(s.Dir, "index.html"))
	m, _ := os.ReadFile(filepath.Join(s.Dir, "research.md"))
	if !strings.Contains(string(h), `Original one.</p><aside class="research-addition"`) || !strings.Contains(string(h), "기존 내용 정정") || bytes.Contains(h, []byte("<script>alert(1)</script>")) {
		t.Fatal("position/correction/escaping failed")
	}
	if !(bytes.Index(m, []byte("Original one.")) < bytes.Index(m, []byte("> **추가 조사")) && bytes.Index(m, []byte("> **추가 조사")) < bytes.Index(m, []byte("Original two."))) {
		t.Fatal("Markdown anchor failed")
	}
	restored, e := NewStore(s.Dir, s.SkillDir, testOrigin)
	if e != nil {
		t.Fatal(e)
	}
	if len(restored.State.Jobs) != 1 {
		t.Fatal("lost history")
	}
	restored.State.Jobs[0].Hidden = true
	if e = restored.saveLocked(true); e != nil {
		t.Fatal(e)
	}
	m, _ = os.ReadFile(filepath.Join(s.Dir, "research.md"))
	if !bytes.Equal(m, s.baseMD) {
		t.Fatal("hiding did not restore original Markdown")
	}
	restored.State.Jobs[0].Hidden = false
	if e = restored.saveLocked(true); e != nil {
		t.Fatal(e)
	}
}
func TestExternalEditAndStateWriteFailure(t *testing.T) {
	t.Run("external", func(t *testing.T) {
		s := fixture(t)
		path := filepath.Join(s.Dir, "research.md")
		os.WriteFile(path, []byte("External edit"), 0644)
		completed(s)
		if !errors.Is(s.saveLocked(true), ErrConflict) {
			t.Fatal("external edit overwritten")
		}
		b, _ := os.ReadFile(path)
		if string(b) != "External edit" {
			t.Fatal("lost external edit")
		}
	})
	t.Run("state failure rolls back pair", func(t *testing.T) {
		s := fixture(t)
		h, _ := os.ReadFile(filepath.Join(s.Dir, "index.html"))
		m, _ := os.ReadFile(filepath.Join(s.Dir, "research.md"))
		path := filepath.Join(s.Dir, ".research/state.json")
		os.Remove(path)
		os.Mkdir(path, 0700)
		completed(s)
		if s.saveLocked(true) == nil {
			t.Fatal("expected write failure")
		}
		gotH, _ := os.ReadFile(filepath.Join(s.Dir, "index.html"))
		gotM, _ := os.ReadFile(filepath.Join(s.Dir, "research.md"))
		if !bytes.Equal(h, gotH) || !bytes.Equal(m, gotM) {
			t.Fatal("pair not rolled back")
		}
	})
}
func TestResultValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Result)
	}{{"missing source", func(r *Result) { r.Paragraphs[0].SourceIDs = []string{"unknown"} }}, {"script URL", func(r *Result) { r.Sources[0].URL = "javascript:alert(1)" }}, {"private URL", func(r *Result) { r.Sources[0].URL = "http://127.0.0.1/a" }}, {"source ID", func(r *Result) { r.Sources[0].ID = `x\" onload=x` }}, {"unexplained uncertainty", func(r *Result) { r.Status = "partial" }}, {"uncited verified", func(r *Result) { r.Paragraphs[0].SourceIDs = nil }}} {
		t.Run(tc.name, func(t *testing.T) {
			r := result()
			tc.change(r)
			if validateResult(r) == nil {
				t.Fatal("accepted invalid result")
			}
		})
	}
	b, _ := json.Marshal(result())
	if _, e := DecodeResult(string(b)); e != nil {
		t.Fatal(e)
	}
	if _, e := DecodeResult(string(b) + " {}"); e == nil {
		t.Fatal("accepted trailing JSON")
	}
}
func request(app *Server, method, path, body, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, testOrigin+path, strings.NewReader(body))
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-RetroTech-Request", "1")
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, r)
	return w
}
func awaitJob(t *testing.T, s *Store, id string, status string) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		_, st := s.Snapshot()
		for _, j := range st.Jobs {
			if j.ID == id && j.Status == status {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	_, st := s.Snapshot()
	t.Fatalf("job never became %s: %+v", status, st.Jobs[0])
}
func TestHTTPJobsCancellationAndSecurity(t *testing.T) {
	s := fixture(t)
	gate := make(chan bool, 1)
	app := NewServer(s, func(ctx context.Context, p string, r Request, progress func(string)) (*Result, Answered, error) {
		if !strings.Contains(p, "Original one.") {
			return nil, Answered{}, errors.New("missing story")
		}
		select {
		case <-gate:
			return result(), Answered{}, nil
		case <-ctx.Done():
			return nil, Answered{}, ctx.Err()
		}
	})
	defer app.Close()
	body := `{"anchorId":"research-p-002","question":"What happened?","provider":"codex","model":"gpt-6.1-sol","effort":"high","parentId":""}`
	if w := request(app, "POST", "/api/jobs", body, "https://attacker.example"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	r := httptest.NewRequest("GET", "http://evil.example/api/state", nil)
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("host accepted")
	}
	if w := request(app, "GET", "/.research/state.json", "", testOrigin); w.Code != 404 {
		t.Fatal("arbitrary file exposed")
	}
	w = request(app, "POST", "/api/jobs", body, testOrigin)
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	var j Job
	json.Unmarshal(w.Body.Bytes(), &j)
	if w := request(app, "POST", "/api/jobs", body, testOrigin); w.Code != 400 {
		t.Fatal("parallel write accepted")
	}
	gate <- true
	awaitJob(t, s, j.ID, "completed")
	w = request(app, "POST", "/api/jobs", body, testOrigin)
	json.Unmarshal(w.Body.Bytes(), &j)
	if w := request(app, "POST", "/api/cancel", `{"id":"`+j.ID+`"}`, testOrigin); w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	awaitJob(t, s, j.ID, "cancelled")
}

// fakeCatalog stands in for the gateway's model list.
func fakeCatalog(context.Context) (assist.Catalog, error) {
	return assist.Catalog{DefaultTier: "standard", Tiers: []assist.TierInfo{
		{ID: "deep", Label: "Deep", Candidates: []string{"Opus 5.5 xhigh", "GPT-6.2-Sol xhigh"}},
		{ID: "standard", Label: "Standard", Candidates: []string{"Opus 5.5 high", "GPT-6.2-Sol high"}},
	}, Models: []assist.ModelInfo{
		{Provider: "claude", Model: "opus", Label: "Opus 5.5", Efforts: []string{"low", "medium", "high", "xhigh", "max"}},
		{Provider: "codex", Model: "sol", Label: "GPT-6.2-Sol", Efforts: []string{"low", "medium", "high", "xhigh", "max", "ultra"}},
	}}, nil
}

// The sidebar's menus come from the gateway: a tier by default, or a model and
// effort. The server checks only the shape of the pick; the gateway owns the
// list, so a request carries the pick to the runner unchanged.
func TestModelChoiceReachesTheRunner(t *testing.T) {
	s := fixture(t)
	var mu sync.Mutex
	var got []Request
	app := NewServer(s, func(ctx context.Context, p string, r Request, progress func(string)) (*Result, Answered, error) {
		mu.Lock()
		got = append(got, r)
		mu.Unlock()
		return result(), Answered{Provider: "codex", Model: "gpt-6.2-sol", Effort: "xhigh"}, nil
	})
	defer app.Close()
	run := func(body string) *httptest.ResponseRecorder {
		return request(app, "POST", "/api/jobs", `{"anchorId":"research-p-002","question":"What happened?",`+body+`,"parentId":""}`, testOrigin)
	}
	for _, body := range []string{
		`"tier":"deep","model":"opus"`,
		`"tier":"deep","effort":"high"`,
		`"provider":"codex","effort":"high"`,
		`"provider":"","model":"","effort":""`,
	} {
		if w := run(body); w.Code != 400 {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	for _, body := range []string{`"tier":"deep"`, `"provider":"claude","model":"fable","effort":"max"`} {
		w := run(body)
		if w.Code != 202 {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
		var j Job
		json.Unmarshal(w.Body.Bytes(), &j)
		awaitJob(t, s, j.ID, "completed")
	}
	mu.Lock()
	defer mu.Unlock()
	want := []Request{
		{AnchorID: "research-p-002", Question: "What happened?", Tier: "deep"},
		{AnchorID: "research-p-002", Question: "What happened?", Provider: "claude", Model: "fable", Effort: "max"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runner got %+v, want %+v", got, want)
	}
	// The saved addition names what answered, not the tier that was asked.
	_, st := s.Snapshot()
	if a := st.Jobs[0].Answered; a == nil || a.Model != "gpt-6.2-sol" || a.Effort != "xhigh" {
		t.Errorf("answered = %+v", a)
	}
	h, _ := os.ReadFile(filepath.Join(s.Dir, "index.html"))
	if !bytes.Contains(h, []byte("<span>gpt-6.2-sol · xhigh</span>")) {
		t.Error("the addition lost the model that answered")
	}
	m, _ := os.ReadFile(filepath.Join(s.Dir, "research.md"))
	if !bytes.Contains(m, []byte(" · gpt-6.2-sol / xhigh\n")) {
		t.Errorf("research.md lost the model that answered:\n%s", m)
	}
}

// GET /api/models serves the gateway's list, or its error for the sidebar.
func TestModelsEndpoint(t *testing.T) {
	s := fixture(t)
	app := NewServer(s, func(context.Context, string, Request, func(string)) (*Result, Answered, error) {
		return nil, Answered{}, errors.New("unused")
	})
	defer app.Close()
	app.Catalog = fakeCatalog
	w := request(app, "GET", "/api/models", "", testOrigin)
	var c assist.Catalog
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.DefaultTier != "standard" || len(c.Models) != 2 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	app.Catalog = func(ctx context.Context) (assist.Catalog, error) {
		return assist.LoadCatalog(ctx, llmgateway.New(gatewaytest.Off(t)))
	}
	w = request(app, "GET", "/api/models", "", testOrigin)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "llm-gateway가 실행 중이 아닙니다") {
		t.Fatalf("gateway off: %d %s", w.Code, w.Body)
	}
}

// The default runner asks the gateway for web search and the result schema
// and keeps what answered; a gateway error becomes the job's message.
func TestGatewayRunner(t *testing.T) {
	gw := gatewaytest.New(t)
	raw, _ := json.Marshal(result())
	gw.Reply = func(req llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"codex","model":"gpt-6.2-sol","effort":"xhigh","tier":"deep","text":"","json":` + string(raw) + `}`
	}
	var progress []string
	res, answered, e := GatewayRunner(gw.Client())(t.Context(), "Prompt", Request{Tier: "deep"}, func(m string) { progress = append(progress, m) })
	if e != nil {
		t.Fatal(e)
	}
	if res.Title != "A follow-up" || answered != (Answered{Provider: "codex", Model: "gpt-6.2-sol", Effort: "xhigh"}) || len(progress) != 1 {
		t.Errorf("result %+v, answered %+v, progress %v", res, answered, progress)
	}
	req := gw.Requests()[0]
	if req.App != "retrotech" || req.Feature != "research" || req.Web != "search" || req.Tier != "deep" || req.TimeoutSec != 900 || string(req.Schema) != Schema {
		t.Errorf("request = %+v", req)
	}
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 504, `{"ok":false,"error":{"code":"timeout","message":"Codex가 900초 안에 답하지 않았습니다","hint":"질문 범위를 좁히세요."}}`
	}
	if _, _, e := GatewayRunner(gw.Client())(t.Context(), "Prompt", Request{Tier: "deep"}, func(string) {}); e == nil || e.Error() != "Codex가 900초 안에 답하지 않았습니다 — 질문 범위를 좁히세요." {
		t.Errorf("error = %v", e)
	}
}

// The installed report already holds answers saved before the gateway, which
// name the model they asked for. They still load and render under it, and a
// follow-up runs on a current pick.
func TestPreGatewayHistoryStaysUsable(t *testing.T) {
	s := fixture(t)
	old := completed(s)
	old.Request.Model = "gpt-6-sol"
	if e := s.saveLocked(true); e != nil {
		t.Fatal(e)
	}
	restored, e := NewStore(s.Dir, s.SkillDir, testOrigin)
	if e != nil {
		t.Fatal(e)
	}
	h, _ := os.ReadFile(filepath.Join(s.Dir, "index.html"))
	if !bytes.Contains(h, []byte("<span>gpt-6-sol · high</span>")) {
		t.Fatal("history lost the model that answered")
	}
	app := NewServer(restored, func(ctx context.Context, p string, r Request, progress func(string)) (*Result, Answered, error) {
		return result(), Answered{Provider: "claude", Model: "claude-opus-5-5", Effort: "high"}, nil
	})
	defer app.Close()
	body, _ := json.Marshal(Request{AnchorID: old.Request.AnchorID, Question: "And then?", Tier: "standard", ParentID: old.ID})
	w := request(app, "POST", "/api/jobs", string(body), testOrigin)
	if w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	var j Job
	json.Unmarshal(w.Body.Bytes(), &j)
	awaitJob(t, restored, j.ID, "completed")
}

// workbench.js looks these menus up by id; renaming one side only leaves the
// sidebar unable to send.
func TestPanelMenuIdsAreWiredUp(t *testing.T) {
	panel, _ := assets.ReadFile("assets/panel.html")
	js, _ := assets.ReadFile("assets/workbench.js")
	for _, id := range []string{"research-tier", "research-tier-hint", "research-model", "research-model-knob", "research-effort", "research-effort-knob"} {
		if !bytes.Contains(panel, []byte(`id="`+id+`"`)) || !bytes.Contains(js, []byte(`$('`+id+`')`)) {
			t.Errorf("#%s is not in both panel.html and workbench.js", id)
		}
	}
	if bytes.Contains(panel, []byte("<option value=\"codex:")) {
		t.Error("the panel lists models again; the menu comes from GET /api/models")
	}
}

// The skill once went missing with a Mac and the reader kept answering without
// it for weeks. Each Mac now reaches the Dropbox skill through a link, so a
// missing or broken link stops the reader before it serves a question.
func TestMissingSkillStopsTheReader(t *testing.T) {
	s := fixture(t)
	broken := filepath.Join(t.TempDir(), "research-retrotech")
	if e := os.Symlink(filepath.Join(t.TempDir(), "not-synced"), broken); e != nil {
		t.Fatal(e)
	}
	notAFile := t.TempDir()
	os.Mkdir(filepath.Join(notAFile, "SKILL.md"), 0755)
	for name, skill := range map[string]string{
		"no link":              filepath.Join(t.TempDir(), "research-retrotech"),
		"broken link":          broken,
		"folder without skill": t.TempDir(),
		"SKILL.md is a folder": notAFile,
	} {
		_, e := NewStore(s.Dir, skill, testOrigin)
		if !errors.Is(e, ErrSkillMissing) || !strings.Contains(e.Error(), filepath.Join(skill, "SKILL.md")) {
			t.Errorf("%s: NewStore error = %v, want ErrSkillMissing naming the path", name, e)
		}
	}
	link := filepath.Join(t.TempDir(), "research-retrotech")
	if e := os.Symlink(s.SkillDir, link); e != nil {
		t.Fatal(e)
	}
	if _, e := NewStore(s.Dir, link, testOrigin); e != nil {
		t.Fatalf("a link to the skill was refused: %v", e)
	}
}
func TestRulesAreExplicitAndDeduplicated(t *testing.T) {
	s := fixture(t)
	j := completed(s)
	if e := s.saveLocked(true); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.SkillDir, "references/follow-up-learnings.md")
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("rule auto-applied")
	}
	selections := []RuleSelection{{JobID: j.ID, Rule: j.Result.Learning.Rule}}
	if _, e := s.ApplyRules(selections); e != nil {
		t.Fatal(e)
	}
	if _, e := s.ApplyRules(selections); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(path)
	if strings.Count(string(b), "<!-- research-rule:") != 1 {
		t.Fatal("duplicate rule")
	}
	skill, _ := os.ReadFile(filepath.Join(s.SkillDir, "SKILL.md"))
	if !bytes.Contains(skill, []byte("Original guidance.")) {
		t.Fatal("lost original skill")
	}
}

func TestFollowUpUsesSelectedConversation(t *testing.T) {
	s := fixture(t)
	first := completed(s)
	first.ID = "first"
	first.Result.Title = "Chosen old investigation"
	for i := 0; i < 6; i++ {
		j := completed(s)
		j.ID = string(rune('b' + i))
		j.Result.Title = "Other investigation"
	}
	question := &Job{Request: Request{Question: "Explain that old result", AnchorID: s.Anchors[1].ID, ParentID: "first"}}
	prompt := s.promptLocked(question, s.Anchors[1])
	if !strings.Contains(prompt, "Chosen old investigation") || strings.Contains(prompt, `"title":"Other investigation"`) {
		t.Fatal("follow-up lost its selected parent")
	}
}

func TestFileOriginConnection(t *testing.T) {
	s := fixture(t)
	app := NewServer(s, nil)
	defer app.Close()
	check := func(method, path, origin, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, testOrigin+path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-RetroTech-Token", token)
		r.Header.Set("X-RetroTech-Request", "1")
		r.Header.Set("Content-Type", "application/json")
		if method == "OPTIONS" {
			r.Header.Set("Access-Control-Request-Method", "POST")
			r.Header.Set("Access-Control-Request-Headers", "content-type,x-retrotech-request,x-retrotech-token")
		}
		w := httptest.NewRecorder()
		app.Handler().ServeHTTP(w, r)
		return w
	}
	for _, token := range []string{"", "wrong-token"} {
		if w := check("GET", "/api/state", "null", token, ""); w.Code != 403 {
			t.Fatal("opaque origin accessed state without report capability")
		}
	}
	if w := check("OPTIONS", "/api/jobs", "null", "", ""); w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatal("file preflight failed")
	}
	if w := check("OPTIONS", "/api/jobs", "https://evil.example", "", ""); w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("website preflight allowed")
	}
	if w := check("GET", "/api/state", "https://evil.example", s.browserToken, ""); w.Code != 403 {
		t.Fatal("website used file capability")
	}
	if w := check("GET", "/", "null", s.browserToken, ""); w.Code != 403 {
		t.Fatal("CORS must be limited to API")
	}
	if w := check("GET", "/api/state", "null", s.browserToken, ""); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "null" {
		t.Fatal("file GET denied")
	}
	j := completed(s)
	if e := s.saveLocked(true); e != nil {
		t.Fatal(e)
	}
	if w := check("POST", "/api/visibility", "null", s.browserToken, `{"id":"`+j.ID+`","hidden":true}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if !j.Hidden {
		t.Fatal("authenticated file mutation did not persist")
	}
	token := s.browserToken
	restored, e := NewStore(s.Dir, s.SkillDir, testOrigin)
	if e != nil {
		t.Fatal(e)
	}
	if restored.browserToken != token {
		t.Fatal("restarting invalidates an already open report")
	}
	other := fixture(t)
	if other.browserToken == token {
		t.Fatal("reports share a capability")
	}
}
