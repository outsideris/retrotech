package assist

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/outsideris/retrotech/internal/llmgateway"
	"github.com/outsideris/retrotech/internal/llmgateway/gatewaytest"
)

// answer makes the fake gateway return meta as the structured result.
func answer(meta string) func(llmgateway.Request) (int, string) {
	return func(llmgateway.Request) (int, string) {
		return 200, `{"ok":true,"provider":"claude","model":"claude-opus-5-5","effort":"xhigh","tier":"deep","text":"(본문은 쓰지 않는다)","json":` + meta + `}`
	}
}

// TestAnalyzeScript goes from a script to the finished metadata: what is asked
// for (feature, limit, schema, the page's own title) and how the answer is
// tidied up and matched with the script's links.
func TestAnalyzeScript(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "<title>Apache Subversion | Apache</title>")
	}))
	defer page.Close()
	gw := gatewaytest.New(t)
	gw.Reply = answer(`{"title":" Episode 2i Subversion ","id":" 2i ","description":" 요약. ","references":[{"title":"Apache Subversion","url":"` + page.URL + `/svn"},{"title":"지어낸 링크","url":"https://invented.example/"}]}`)

	sm, meta, err := AnalyzeScript(t.Context(), gw.Client(), Choice{Tier: "deep"}, "# Episode 2i Subversion\n\n[여기]("+page.URL+"/svn)\n")
	if err != nil {
		t.Fatal(err)
	}
	want := ScriptMeta{Title: "2i Subversion", ID: "2i", Description: "요약.", References: []ScriptRef{{Title: "Apache Subversion", URL: page.URL + "/svn"}}}
	if !reflect.DeepEqual(sm, want) || meta.Tier != "deep" || meta.Model != "claude-opus-5-5" {
		t.Errorf("got %+v / %+v, want %+v", sm, meta, want)
	}
	req := gw.Requests()[0]
	if req.Feature != "analyze" || req.TimeoutSec != AnalyzeTimeoutSec || req.Tier != "deep" || req.Web != "" {
		t.Errorf("request = %+v", req)
	}
	if !strings.Contains(req.Prompt, "1. 여기 | "+page.URL+"/svn | Apache Subversion | Apache\n") {
		t.Errorf("the link is not listed with its page title:\n%s", req.Prompt)
	}
	var schema struct {
		Required             []string
		AdditionalProperties *bool
		Properties           map[string]any
	}
	if err := json.Unmarshal(req.Schema, &schema); err != nil {
		t.Fatalf("schema: %v", err)
	}
	if schema.AdditionalProperties == nil || *schema.AdditionalProperties || len(schema.Required) != len(schema.Properties) || len(schema.Required) != 4 {
		t.Errorf("schema must require all four fields and allow no others: %s", req.Schema)
	}
}

func TestAnalyzeScriptRefusesAnEmptyResult(t *testing.T) {
	gw := gatewaytest.New(t)
	for name, reply := range map[string]string{
		"no structured result":      `{"ok":true,"text":"죄송합니다"}`,
		"null":                      `{"ok":true,"text":"","json":null}`,
		"neither title nor summary": `{"ok":true,"text":"","json":{"title":" ","id":"","description":"","references":[]}}`,
	} {
		gw.Reply = func(llmgateway.Request) (int, string) { return 200, reply }
		if sm, _, err := AnalyzeScript(t.Context(), gw.Client(), Choice{Tier: "light"}, "대본"); err == nil {
			t.Errorf("%s: got %+v, want an error", name, sm)
		}
	}
}

// Scripts head their title with "Episode" ("Episode 2i Subversion") but the
// published title starts at the episode id, so the label is dropped on import.
func TestNormalizeScriptTitle(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"the script label is dropped", "Episode 2i Subversion", "2i Subversion"},
		{"lowercase label too", "episode 2i Subversion", "2i Subversion"},
		{"a separator after the label goes with it", "Episode: 2i Subversion", "2i Subversion"},
		{"a dash separator too", "Episode - 2i Subversion", "2i Subversion"},
		{"surrounding whitespace is trimmed", "  Episode 2i Subversion  ", "2i Subversion"},
		{"a title without the label is untouched", "2h. VCS: Subversion", "2h. VCS: Subversion"},
		{"a word merely starting with episode is untouched", "Episodes of Subversion", "Episodes of Subversion"},
		{"the label mid-title is untouched", "2i. Episode Subversion", "2i. Episode Subversion"},
		{"a title that is only the label is kept", "Episode", "Episode"},
		{"empty stays empty", "", ""},
	}
	for _, tt := range tests {
		if got := normalizeScriptTitle(tt.in); got != tt.want {
			t.Errorf("%s: normalizeScriptTitle(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

// TestReconcileRefs: the final reference list is exactly the extracted links in
// document order — model omissions fall back, model inventions are dropped.
func TestReconcileRefs(t *testing.T) {
	links := []Link{
		{Text: "John Resig", URL: "https://johnresig.com/"},
		{Text: "", URL: "https://jquery.com/"},
		{Text: "", URL: "https://unknown.example.com/x"},
	}
	refs := []ScriptRef{
		{Title: "jQuery", URL: "https://jquery.com/"},                  // out of order: fine
		{Title: "John Resig: Homepage", URL: "https://johnresig.com/"}, // titled
		{Title: "Invented", URL: "https://not-in-script.example.com/"}, // invented: dropped
		{Title: "  ", URL: "https://unknown.example.com/x"},            // blank title: fallback
	}
	got := reconcileRefs(links, refs)
	want := []ScriptRef{
		{Title: "John Resig: Homepage", URL: "https://johnresig.com/"},
		{Title: "jQuery", URL: "https://jquery.com/"},
		{Title: "https://unknown.example.com/x", URL: "https://unknown.example.com/x"}, // no title, no anchor → URL
	}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ref %d: got %#v, want %#v", i, got[i], want[i])
		}
	}

	// Anchor-text fallback when the model skips a link entirely.
	got = reconcileRefs([]Link{{Text: "앵커", URL: "https://a.example.com/"}}, nil)
	if len(got) != 1 || got[0].Title != "앵커" {
		t.Errorf("anchor fallback: %#v", got)
	}
}

// TestAnalyzePromptListsEveryLink: every extracted URL must reach the prompt (the
// model can only title what it is shown), along with the naming rules and what
// is known about each link.
func TestAnalyzePromptListsEveryLink(t *testing.T) {
	links := []Link{
		{Text: "John Resig", URL: "https://johnresig.com/"},
		{Text: "", URL: "https://en.wikipedia.org/wiki/JSONP"},
	}
	p := analyzePrompt("대본 본문", links, map[string]string{"https://en.wikipedia.org/wiki/JSONP": "JSONP - Wikipedia"})
	for _, must := range []string{
		"1. John Resig | https://johnresig.com/ | (없음)\n",
		"2. (없음) | https://en.wikipedia.org/wiki/JSONP | JSONP - Wikipedia\n",
		refTitleRules,
		"대본 본문",
	} {
		if !strings.Contains(p, must) {
			t.Errorf("prompt missing %q", must)
		}
	}

	if p := analyzePrompt("대본 본문", nil, nil); strings.Contains(p, "링크 목록") || !strings.Contains(p, "빈 배열") {
		t.Errorf("a script without links should ask for an empty list:\n%s", p)
	}
}
