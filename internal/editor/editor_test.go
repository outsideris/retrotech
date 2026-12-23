package editor

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/outsideris/retrotech/internal/editor/assist"
	"github.com/outsideris/retrotech/internal/llmgateway"
	"github.com/outsideris/retrotech/internal/llmgateway/gatewaytest"
	"github.com/outsideris/retrotech/internal/parser"
)

// newTestServer starts the editor over a temp repo seeded with the directories
// the editor needs (content/episodes for storage, public/ for preview assets).
// Its gateway socket is one nothing listens on, so no test can reach the real
// llm-gateway and spend subscription usage.
func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	return newTestServerWith(t, gatewaytest.Off(t))
}

// newTestServerWith is newTestServer with Assist calls going to socket.
func newTestServerWith(t *testing.T, socket string) (*httptest.Server, string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "content", "episodes"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "public"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "public", "styles.css"), []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}

	ed, err := New(Config{RepoDir: repo, GatewaySocket: socket})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv := httptest.NewServer(ed.Handler())
	t.Cleanup(srv.Close)
	return srv, repo
}

func do(t *testing.T, srv *httptest.Server, method, path string, body any) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, srv.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, data
}

func mustStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("status: got %d, want %d", resp.StatusCode, want)
	}
}

func TestNewRejectsRepoWithoutEpisodes(t *testing.T) {
	if _, err := New(Config{RepoDir: t.TempDir()}); err == nil {
		t.Fatal("expected New to reject a repo with no content/episodes")
	}
}

func TestAPIEpisodeLifecycle(t *testing.T) {
	srv, repo := newTestServer(t)

	resp, body := do(t, srv, "GET", "/_write/api/episodes", nil)
	mustStatus(t, resp, http.StatusOK)
	if strings.TrimSpace(string(body)) != "[]" {
		t.Errorf("expected empty list, got %s", body)
	}

	form := EpisodeForm{
		ID: "9z", Title: "Test Episode\n", Date: "2026/06/21",
		Description:   "설명\n",
		EnclosureURL:  "https://retrotech-episodes.outsider.dev/9z.mp3",
		EnclosureSize: 1000, Duration: "10:00",
		Structured: true, Intro: "intro",
		References: []Reference{{Text: "Go", URL: "https://go.dev"}},
	}

	if err := NewStore(filepath.Join(repo, "content", "episodes")).Create(form); err != nil {
		t.Fatal(err)
	}

	resp, body = do(t, srv, "GET", "/_write/api/episodes/9z", nil)
	mustStatus(t, resp, http.StatusOK)
	var got EpisodeForm
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "Test Episode\n" {
		t.Errorf("title: got %q", got.Title)
	}
	if len(got.References) != 1 || got.References[0].URL != "https://go.dev" {
		t.Errorf("references: %#v", got.References)
	}

	resp, body = do(t, srv, "GET", "/_write/api/episodes", nil)
	mustStatus(t, resp, http.StatusOK)
	var list []EpisodeSummary
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "9z" || list[0].Duration != "10:00" {
		t.Errorf("list: %#v", list)
	}

	form.Duration = "20:00"
	resp, _ = do(t, srv, "PUT", "/_write/api/episodes/9z", form)
	mustStatus(t, resp, http.StatusOK)
	resp, body = do(t, srv, "GET", "/_write/api/episodes/9z", nil)
	json.Unmarshal(body, &got)
	if got.Duration != "20:00" {
		t.Errorf("after update, duration = %q", got.Duration)
	}

	resp, _ = do(t, srv, "DELETE", "/_write/api/episodes/9z", nil)
	mustStatus(t, resp, http.StatusNoContent)
	resp, _ = do(t, srv, "GET", "/_write/api/episodes/9z", nil)
	mustStatus(t, resp, http.StatusNotFound)
}

// TestAPIDerivedDescription: over HTTP, a structured episode's description
// follows the intro (links stripped) regardless of what the client sends — the
// UI keeps description in a hidden, possibly stale field, so the server must
// never trust it.
func TestAPIDerivedDescription(t *testing.T) {
	srv, repo := newTestServer(t)
	form := EpisodeForm{
		ID: "9z", Title: "T\n", Date: "2026/08/02",
		Description:  "클라이언트가 보낸 값",
		EnclosureURL: "https://retrotech-episodes.outsider.dev/9z.mp3",
		Duration:     "10:00",
		Structured:   true, Intro: "[Go](https://go.dev) 이야기.",
	}

	if err := NewStore(filepath.Join(repo, "content", "episodes")).Create(form); err != nil {
		t.Fatal(err)
	}

	// Intro edit → description follows, in the response and on re-read.
	form.Intro = "[새로운](https://go.dev) 도입부."
	resp, body := do(t, srv, "PUT", "/_write/api/episodes/9z", form)
	mustStatus(t, resp, http.StatusOK)
	var got EpisodeForm
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if want := "새로운 도입부.\n"; got.Description != want {
		t.Errorf("update response description = %q, want %q", got.Description, want)
	}

	// Unchanged intro + stale client description → stored description kept.
	form.Description = "stale hidden field"
	resp, _ = do(t, srv, "PUT", "/_write/api/episodes/9z", form)
	mustStatus(t, resp, http.StatusOK)
	resp, body = do(t, srv, "GET", "/_write/api/episodes/9z", nil)
	mustStatus(t, resp, http.StatusOK)
	json.Unmarshal(body, &got)
	if want := "새로운 도입부.\n"; got.Description != want {
		t.Errorf("stale client description leaked through: %q, want %q", got.Description, want)
	}
}

// TestSaveWithoutChaptersKeepsThem: the UI has no chapter field, so what it
// sends back never mentions them. That must not delete the episode's chapters
// — it silently dropped all nine of 2i's, which would have taken them out of
// every subscriber's feed on the next deploy. An empty list is a deliberate
// "no chapters" and does clear them.
func TestSaveWithoutChaptersKeepsThem(t *testing.T) {
	srv, repo := newTestServer(t)
	chapters := []parser.Chapter{{Start: "00:00", Title: "인트로"}, {Start: "02:41", Title: "본론"}}
	form := EpisodeForm{
		ID: "9z", Title: "9z. Test", Date: "2026/09/20", Duration: "10:00",
		EnclosureURL: "https://retrotech-episodes.outsider.dev/9z.mp3",
		Structured:   true, Intro: "intro", Chapters: chapters,
	}
	if err := NewStore(filepath.Join(repo, "content", "episodes")).Create(form); err != nil {
		t.Fatal(err)
	}

	// fromUI is a loaded form as app.js sends it back: no "chapters" key.
	fromUI := func(path string) map[string]any {
		t.Helper()
		resp, body := do(t, srv, "GET", path, nil)
		mustStatus(t, resp, http.StatusOK)
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatal(err)
		}
		delete(m, "chapters")
		delete(m, "feedDescription")
		return m
	}
	save := func(path string, m map[string]any) []parser.Chapter {
		t.Helper()
		resp, body := do(t, srv, "PUT", path, m)
		mustStatus(t, resp, http.StatusOK)
		var got EpisodeForm
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		return got.Chapters
	}

	const episode = "/_write/api/episodes/9z"
	edited := fromUI(episode)
	edited["title"] = "9z. VCS: Test"
	if got := save(episode, edited); !reflect.DeepEqual(got, chapters) {
		t.Errorf("a title edit changed the chapters: got %#v, want %#v", got, chapters)
	}
	edited["chapters"] = []any{}
	if got := save(episode, edited); len(got) != 0 {
		t.Errorf("an empty list should clear the chapters, got %#v", got)
	}

	// The same goes for a draft, up to and including publishing it.
	drafts := NewDraftStore(filepath.Join(repo, "content", "drafts"))
	slug, draft, err := drafts.Create()
	if err != nil {
		t.Fatal(err)
	}
	draft.ID, draft.Title, draft.Chapters = "9y", "9y. Draft", chapters
	if err := drafts.Save(slug, draft); err != nil {
		t.Fatal(err)
	}
	if got := save("/_write/api/drafts/"+slug, fromUI("/_write/api/drafts/"+slug)); !reflect.DeepEqual(got, chapters) {
		t.Errorf("auto-saving a draft changed its chapters: got %#v, want %#v", got, chapters)
	}
}

func TestAPIErrorCodes(t *testing.T) {
	srv, _ := newTestServer(t)

	// Valid slug, but no such episode.
	resp, _ := do(t, srv, "GET", "/_write/api/episodes/zz", nil)
	mustStatus(t, resp, http.StatusNotFound)

	// Invalid slug (dot is not allowed).
	resp, _ = do(t, srv, "GET", "/_write/api/episodes/a.b", nil)
	mustStatus(t, resp, http.StatusBadRequest)

	// Malformed JSON body.
	req, _ := http.NewRequest("PUT", srv.URL+"/_write/api/episodes/zz", strings.NewReader("{not json"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	mustStatus(t, resp, http.StatusBadRequest)
}

func TestAPIPreviewRendersEpisode(t *testing.T) {
	srv, _ := newTestServer(t)
	form := EpisodeForm{
		ID: "2h", Title: "Preview Title", Date: "2026/06/21",
		Description: "desc", Duration: "5:00",
		Structured: true, Intro: "hello world",
		References: []Reference{{Text: "Go", URL: "https://go.dev"}},
	}
	resp, body := do(t, srv, "POST", "/_write/api/preview", form)
	mustStatus(t, resp, http.StatusOK)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("content-type: %s", ct)
	}
	html := string(body)
	if !strings.Contains(html, "Preview Title") {
		t.Errorf("preview missing title")
	}
	if !strings.Contains(html, `href="https://go.dev"`) {
		t.Errorf("preview missing reference link")
	}
}

// TestRefusesOtherWebsites sends what a page on another site could make the
// author's browser send, and what the editor's own page and plain tools send.
func TestRefusesOtherWebsites(t *testing.T) {
	srv, repo := newTestServer(t)
	drafts := func() int {
		files, _ := filepath.Glob(filepath.Join(repo, "content", "drafts", "*.json"))
		return len(files)
	}
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	for _, c := range []struct {
		name, method, path, host string
		header                   map[string]string
		want                     int
	}{
		{"another site posts", "POST", "/_write/api/drafts", "",
			map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"another site posts from an old browser", "POST", "/_write/api/drafts", "",
			map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"a sandboxed page posts", "POST", "/_write/api/drafts", "",
			map[string]string{"Origin": "null", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"another local server posts", "POST", "/_write/api/drafts", "",
			map[string]string{"Origin": "http://127.0.0.1:3000", "Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"a name that resolves here reads", "GET", "/_write/api/drafts", "evil.example" + port,
			map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusForbidden},
		{"a name that resolves here posts", "POST", "/_write/api/drafts", "evil.example" + port,
			map[string]string{"Origin": "http://evil.example" + port, "Sec-Fetch-Site": "same-origin"}, http.StatusForbidden},

		{"the editor page reads", "GET", "/_write/api/drafts", "",
			map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"the editor page posts", "POST", "/_write/api/drafts", "",
			map[string]string{"Origin": srv.URL, "Sec-Fetch-Site": "same-origin"}, http.StatusCreated},
		{"the editor page posts, opened as localhost", "POST", "/_write/api/drafts", "localhost" + port,
			map[string]string{"Origin": "http://localhost" + port, "Sec-Fetch-Site": "same-origin"}, http.StatusCreated},
		{"curl posts", "POST", "/_write/api/drafts", "", nil, http.StatusCreated},
	} {
		before := drafts()
		req, err := http.NewRequest(c.method, srv.URL+c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = c.host // empty means the address in the URL
		for k, v := range c.header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: status %d, want %d", c.name, resp.StatusCode, c.want)
		}
		if made := drafts() - before; (made == 1) != (c.want == http.StatusCreated) {
			t.Errorf("%s: made %d drafts", c.name, made)
		}
	}
}

func TestServesUIAndPublicAssets(t *testing.T) {
	srv, _ := newTestServer(t)

	resp, body := do(t, srv, "GET", "/_write/", nil)
	mustStatus(t, resp, http.StatusOK)
	if !strings.Contains(string(body), "<title>RetroTech") {
		t.Errorf("index.html not served")
	}

	resp, _ = do(t, srv, "GET", "/_write/app.js", nil)
	mustStatus(t, resp, http.StatusOK)
	// Embedded UI must be uncacheable so app updates aren't masked by a stale
	// cache on the fixed loopback origin.
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("app.js Cache-Control = %q, want no-store", cc)
	}
	// app.js imports these; a browser refuses a module that is not served as
	// JavaScript, and then nothing on the page works.
	for _, name := range []string{"draft-form.mjs", "edit-session.mjs"} {
		resp, _ = do(t, srv, "GET", "/_write/"+name, nil)
		mustStatus(t, resp, http.StatusOK)
		if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Errorf("%s Content-Type = %q, want JavaScript", name, ct)
		}
	}

	// public/ asset, used by preview pages.
	resp, _ = do(t, srv, "GET", "/styles.css", nil)
	mustStatus(t, resp, http.StatusOK)

	// "/" redirects to the editor (no-follow client to observe the 302).
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/_write/" {
		t.Errorf("root: status %d, location %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestDraftAPILifecycle(t *testing.T) {
	srv, repo := newTestServer(t)

	resp, body := do(t, srv, "POST", "/_write/api/drafts", nil)
	mustStatus(t, resp, http.StatusCreated)
	var created struct {
		Slug string      `json:"slug"`
		Form EpisodeForm `json:"form"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if created.Slug == "" || !created.Form.Structured {
		t.Fatalf("create response: %s", body)
	}
	slug := created.Slug
	if _, err := os.Stat(filepath.Join(repo, "content", "drafts", slug+".json")); err != nil {
		t.Fatalf("draft json not written: %v", err)
	}

	resp, body = do(t, srv, "GET", "/_write/api/drafts", nil)
	mustStatus(t, resp, http.StatusOK)
	var list []DraftSummary
	json.Unmarshal(body, &list)
	if len(list) != 1 || list[0].Slug != slug {
		t.Errorf("draft list: %#v", list)
	}

	f := created.Form
	f.ID, f.Title = "2h", "Draft Title"
	f.EnclosureURL, f.Duration = "https://retrotech-episodes.outsider.dev/2h.mp3", "5:00"
	resp, _ = do(t, srv, "PUT", "/_write/api/drafts/"+slug, f)
	mustStatus(t, resp, http.StatusOK)

	resp, body = do(t, srv, "GET", "/_write/api/drafts/"+slug, nil)
	mustStatus(t, resp, http.StatusOK)
	var gf EpisodeForm
	json.Unmarshal(body, &gf)
	if gf.ID != "2h" || gf.Title != "Draft Title" {
		t.Errorf("draft get: %#v", gf)
	}

	resp, body = do(t, srv, "POST", "/_write/api/drafts/"+slug+"/publish", nil)
	mustStatus(t, resp, http.StatusOK)
	var pub map[string]string
	json.Unmarshal(body, &pub)
	if pub["id"] != "2h" {
		t.Errorf("publish response: %s", body)
	}

	// Episode now exists; the draft is gone.
	resp, _ = do(t, srv, "GET", "/_write/api/episodes/2h", nil)
	mustStatus(t, resp, http.StatusOK)
	resp, _ = do(t, srv, "GET", "/_write/api/drafts/"+slug, nil)
	mustStatus(t, resp, http.StatusNotFound)

	// A second draft with the same id is refused and stays a draft.
	drafts := NewDraftStore(filepath.Join(repo, "content", "drafts"))
	second, form, err := drafts.Create()
	if err != nil {
		t.Fatal(err)
	}
	form.ID, form.Title = "2h", "Another"
	if err := drafts.Save(second, form); err != nil {
		t.Fatal(err)
	}
	resp, _ = do(t, srv, "POST", "/_write/api/drafts/"+second+"/publish", nil)
	mustStatus(t, resp, http.StatusConflict)
	if _, err := drafts.Get(second); err != nil {
		t.Errorf("the refused draft is gone: %v", err)
	}
	resp, body = do(t, srv, "GET", "/_write/api/episodes/2h", nil)
	json.Unmarshal(body, &gf)
	if gf.Title != "Draft Title" {
		t.Errorf("the published episode was overwritten: %q", gf.Title)
	}
}

// TestDraftCreateFindOrCreateByID: POST /drafts with {"id"} returns the
// existing draft for that episode id (200) instead of creating another (201) —
// the guard that keeps repeated script imports from piling up drafts.
func TestDraftCreateFindOrCreateByID(t *testing.T) {
	srv, _ := newTestServer(t)

	// Plain create (no body), then stamp the draft with an episode id.
	resp, body := do(t, srv, "POST", "/_write/api/drafts", nil)
	mustStatus(t, resp, http.StatusCreated)
	var created struct {
		Slug string      `json:"slug"`
		Form EpisodeForm `json:"form"`
	}
	json.Unmarshal(body, &created)
	f := created.Form
	f.ID = "2h"
	resp, _ = do(t, srv, "PUT", "/_write/api/drafts/"+created.Slug, f)
	mustStatus(t, resp, http.StatusOK)

	// Create with the same id → the existing draft comes back, no new one.
	resp, body = do(t, srv, "POST", "/_write/api/drafts", map[string]string{"id": "2h"})
	mustStatus(t, resp, http.StatusOK)
	var reused struct {
		Slug string `json:"slug"`
	}
	json.Unmarshal(body, &reused)
	if reused.Slug != created.Slug {
		t.Errorf("want reused slug %q, got %q", created.Slug, reused.Slug)
	}
	resp, body = do(t, srv, "GET", "/_write/api/drafts", nil)
	mustStatus(t, resp, http.StatusOK)
	var list []DraftSummary
	json.Unmarshal(body, &list)
	if len(list) != 1 {
		t.Errorf("draft count = %d, want 1 (no pile-up)", len(list))
	}

	// A different id still creates a fresh draft.
	resp, _ = do(t, srv, "POST", "/_write/api/drafts", map[string]string{"id": "9z"})
	mustStatus(t, resp, http.StatusCreated)
}

func TestDraftPublishWithoutIDIsRejected(t *testing.T) {
	srv, _ := newTestServer(t)
	_, body := do(t, srv, "POST", "/_write/api/drafts", nil)
	var created struct {
		Slug string `json:"slug"`
	}
	json.Unmarshal(body, &created)

	// New draft has no episode id yet → publish is a 400, draft survives.
	resp, _ := do(t, srv, "POST", "/_write/api/drafts/"+created.Slug+"/publish", nil)
	mustStatus(t, resp, http.StatusBadRequest)
	resp, _ = do(t, srv, "GET", "/_write/api/drafts/"+created.Slug, nil)
	mustStatus(t, resp, http.StatusOK)
}

// app.js shows the effort knob and the tier picker through these ids.
// Renaming one in one file and not the other throws at load and leaves the
// sidebar dead, which no Go test would otherwise notice.
func TestAssistPickerIdsAreWiredUp(t *testing.T) {
	html, err := assetsFS.ReadFile("assets/index.html")
	if err != nil {
		t.Fatal(err)
	}
	js, err := assetsFS.ReadFile("assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"assist-tier", "assist-tier-hint", "assist-tuning", "assist-model", "assist-effort", "assist-effort-knob"} {
		if !strings.Contains(string(html), `id="`+id+`"`) {
			t.Errorf("index.html lost #%s", id)
		}
		if !strings.Contains(string(js), `$("`+id+`")`) {
			t.Errorf("app.js no longer looks up #%s", id)
		}
	}
	if strings.Contains(string(js), "assist-providers") || strings.Contains(string(html), "assist-providers") {
		t.Error("the provider buttons are back; the gateway picks the provider for a tier")
	}
}

// The sidebar's pickers come from the gateway's list on every load.
func TestAssistModelsEndpoint(t *testing.T) {
	gw := gatewaytest.New(t)
	srv, _ := newTestServerWith(t, gw.Socket)
	resp, body := do(t, srv, "GET", "/_write/api/assist/models", nil)
	mustStatus(t, resp, http.StatusOK)
	var cat assist.Catalog
	if err := json.Unmarshal(body, &cat); err != nil {
		t.Fatal(err)
	}
	if cat.DefaultTier != "standard" || len(cat.Tiers) != 4 || len(cat.Models) == 0 {
		t.Fatalf("catalog = %s", body)
	}
	if cat.Models[0].Provider != "claude" || cat.Models[0].Model != "opus" || len(cat.Models[0].Efforts) == 0 {
		t.Errorf("first model = %+v", cat.Models[0])
	}
}

// With the gateway off, every Assist call says so and how to check it, as a
// 503 the sidebar shows — there is no CLI to fall back to.
func TestAssistWithTheGatewayOff(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/_write/api/assist/models", nil},
		{"POST", "/_write/api/assist/run", map[string]string{"tier": "standard", "prompt": "hi"}},
		{"POST", "/_write/api/assist/analyze", map[string]string{"tier": "deep", "script": "# Title"}},
	} {
		resp, body := do(t, srv, c.method, c.path, c.body)
		mustStatus(t, resp, http.StatusServiceUnavailable)
		if !strings.Contains(string(body), "llm-gateway가 실행 중이 아닙니다") || !strings.Contains(string(body), "llm-gateway check") {
			t.Errorf("%s: body = %s", c.path, body)
		}
	}
}

func TestAssistRunForwardsTheChoice(t *testing.T) {
	gw := gatewaytest.New(t)
	srv, _ := newTestServerWith(t, gw.Socket)
	resp, body := do(t, srv, "POST", "/_write/api/assist/run", map[string]string{"tier": "standard", "prompt": " hi "})
	mustStatus(t, resp, http.StatusOK)
	var out struct {
		Output string      `json:"output"`
		Meta   assist.Meta `json:"meta"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Output != "OK" || out.Meta.Model != "claude-opus-5-5" || out.Meta.Tier != "standard" || out.Meta.DurationMs != 1200 {
		t.Errorf("response = %s", body)
	}
	resp, _ = do(t, srv, "POST", "/_write/api/assist/run", map[string]string{"provider": "claude", "model": "fable", "effort": "max", "prompt": "hi"})
	mustStatus(t, resp, http.StatusOK)
	reqs := gw.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v", reqs)
	}
	if r := reqs[0]; r.App != "retrotech" || r.Feature != "run" || r.Tier != "standard" || r.Prompt != "hi" || r.TimeoutSec != 180 {
		t.Errorf("tier request = %+v", r)
	}
	// Fable is offered like any model the gateway allows (2026-11-29 decision).
	if r := reqs[1]; r.Provider != "claude" || r.Model != "fable" || r.Effort != "max" || r.Tier != "" {
		t.Errorf("direct request = %+v", r)
	}
}

// The gateway's error reaches the sidebar with its status, message and fix.
func TestAssistRunPassesOnGatewayErrors(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 400, `{"ok":false,"error":{"code":"model_unavailable","message":"이 Mac에 없는 모델입니다: opus-9","hint":"모델 목록을 다시 받아 고르세요."}}`
	}
	srv, _ := newTestServerWith(t, gw.Socket)
	resp, body := do(t, srv, "POST", "/_write/api/assist/run", map[string]string{"model": "opus-9", "prompt": "hi"})
	mustStatus(t, resp, http.StatusBadRequest)
	if !strings.Contains(string(body), "이 Mac에 없는 모델입니다: opus-9 — 모델 목록을 다시 받아 고르세요.") {
		t.Errorf("body = %s", body)
	}
}

// A malformed request is refused here and never reaches the gateway, where it
// would only fail after spending a slot.
func TestAssistRequestValidation(t *testing.T) {
	gw := gatewaytest.New(t)
	srv, _ := newTestServerWith(t, gw.Socket)
	for _, c := range []struct {
		path string
		body map[string]string
	}{
		{"/_write/api/assist/run", map[string]string{"tier": "standard", "prompt": "   "}},
		{"/_write/api/assist/run", map[string]string{"prompt": "hi"}},
		{"/_write/api/assist/run", map[string]string{"tier": "deep", "model": "opus", "prompt": "hi"}},
		{"/_write/api/assist/run", map[string]string{"tier": "deep", "effort": "max", "prompt": "hi"}},
		{"/_write/api/assist/analyze", map[string]string{"tier": "deep", "script": "   "}},
		{"/_write/api/assist/analyze", map[string]string{"script": "# Title"}},
		{"/_write/api/assist/analyze", map[string]string{"tier": "deep", "provider": "claude", "script": "# Title"}},
	} {
		resp, body := do(t, srv, "POST", c.path, c.body)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s %v: status %d %s", c.path, c.body, resp.StatusCode, body)
		}
	}
	if n := len(gw.Requests()); n != 0 {
		t.Errorf("gateway received %d malformed requests", n)
	}
}

func TestAssistAnalyzeForwardsTheChoice(t *testing.T) {
	gw := gatewaytest.New(t)
	gw.Reply = func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"codex","model":"gpt-6.2-sol","effort":"xhigh","tier":"deep","text":"","json":{"title":"2i. Subversion","id":"2i","description":"요약.","references":[]}}`
	}
	srv, _ := newTestServerWith(t, gw.Socket)
	resp, body := do(t, srv, "POST", "/_write/api/assist/analyze", map[string]string{"tier": "deep", "script": "# 2i. Subversion"})
	mustStatus(t, resp, http.StatusOK)
	if !strings.Contains(string(body), `"id":"2i"`) || !strings.Contains(string(body), `"model":"gpt-6.2-sol"`) {
		t.Errorf("body = %s", body)
	}
	if r := gw.Requests()[0]; r.Feature != "analyze" || r.Tier != "deep" || r.TimeoutSec != 600 {
		t.Errorf("request = %+v", r)
	}
}
