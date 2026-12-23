package assist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/outsideris/retrotech/internal/llmgateway"
)

// ScriptRef is one reference the model titled for a link extracted from the
// script: the linked page's title (per refTitleRules) plus its URL.
type ScriptRef struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ScriptMeta is the metadata an LLM extracts from a podcast script: the title
// (the markdown heading), an episode id pulled from that title, a summary the
// editor uses as the episode intro (the frontmatter description is derived
// from the intro at save time), and the script's links titled as references.
type ScriptMeta struct {
	Title       string      `json:"title"`
	ID          string      `json:"id"`
	Description string      `json:"description"`
	References  []ScriptRef `json:"references"`
}

// AnalyzeTimeoutSec is how long the gateway may spend on one script: it reads
// a whole transcript and titles every link in it, so it gets far longer than
// an interactive prompt.
const AnalyzeTimeoutSec = 600

// scriptSchema is the shape of the answer. The gateway holds the model to it and
// returns the object in Response.JSON. Every property has to be required and
// nothing else allowed, or the Codex models refuse the schema.
var scriptSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "title": {"type": "string"},
    "id": {"type": "string"},
    "description": {"type": "string"},
    "references": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {"title": {"type": "string"}, "url": {"type": "string"}},
        "required": ["title", "url"],
        "additionalProperties": false
      }
    }
  },
  "required": ["title", "id", "description", "references"],
  "additionalProperties": false
}`)

// AnalyzeScript asks the gateway to read a podcast script (markdown) and
// return title/id/description plus a titled reference entry for every link in
// the script. The links themselves are extracted in Go (ExtractLinks), as are
// the titles of the pages they point to (pageTitles), and the answer is
// reconciled with them afterwards, so the reference list always covers exactly
// the script's links in document order — the model only words the titles. The
// Meta is the call's telemetry, so a script import shows up in the usage trace
// like any other run.
func AnalyzeScript(ctx context.Context, gw *llmgateway.Client, choice Choice, script string) (ScriptMeta, Meta, error) {
	links := ExtractLinks(script)
	prompt := analyzePrompt(script, links, pageTitles(ctx, links))
	res, meta, err := Run(ctx, gw, Call{Feature: "analyze", Choice: choice, Prompt: prompt, Schema: scriptSchema, TimeoutSec: AnalyzeTimeoutSec})
	if err != nil {
		return ScriptMeta{}, meta, err
	}
	var sm ScriptMeta
	if err := json.Unmarshal(res.JSON, &sm); err != nil {
		return ScriptMeta{}, meta, fmt.Errorf("AI에서 구조화된 분석 결과를 받지 못했습니다: %w", err)
	}
	sm.Title = normalizeScriptTitle(sm.Title)
	sm.ID = strings.TrimSpace(sm.ID)
	sm.Description = strings.TrimSpace(sm.Description)
	if sm.Title == "" && sm.Description == "" {
		return ScriptMeta{}, meta, errors.New("AI가 대본에서 제목도 요약도 찾지 못했습니다")
	}
	sm.References = reconcileRefs(links, sm.References)
	return sm, meta, nil
}

// refTitleRules is the house style for reference titles, derived from the
// published episodes' reference lists (2026-08, episodes 2g/2h being the
// current convention). It is embedded in the analyze prompt so every script
// import follows it; docs/DESIGN.md documents the same rules for humans.
const refTitleRules = `- title 은 대본의 앵커 텍스트가 아니라 **링크가 가리키는 페이지/사이트의 실제 제목**이다. 앵커 텍스트는 힌트로만 쓴다.
- 목록의 "페이지 제목"은 방금 그 페이지에서 읽은 <title> 이다. 여기서 출발하되, 뒤에 붙은 사이트 이름이나 소개 문구는 떼고(예: "Fork Yeah! | USENIX" → "Fork Yeah!") 아래 규칙대로 적는다. "Just a moment...", "One moment, please", "Log in", "X" 처럼 대기·로그인 화면이거나 사이트 이름뿐인 제목은 없는 것으로 본다.
- 제목 표기 규칙(기존 회차의 관례):
  1. 글·논문·영상·발표자료는 그 콘텐츠의 원래 제목 그대로, 원문 언어를 유지한다(번역 금지).
  2. Wikipedia 문서: "<문서 제목>: Wikipedia" — 예: "Brian Behlendorf: Wikipedia".
  3. 인물·회사의 프로필/홈: "<이름>: <플랫폼>" — 예: "Tim O'Reilly: LinkedIn", "Brian Behlendorf: X", 개인 홈은 "<이름>: Homepage".
  4. web.archive.org 스냅샷: 특정 시점의 사이트/홈페이지면 페이지 제목이 있어도 "<연도>년의 <사이트 이름>" — 예: "1997년의 HotWired". 아카이브된 글/문서면 그 글의 원래 제목을 쓴다.
  5. 사이트/프로젝트 홈은 이름만 — 예: "Wired", "Bugzilla".
  6. 제목만으로 무엇인지 모호하거나 같은 제목이 반복되면 "<저자>가 쓴 <제목>" 또는 "<저자>의 <제목>"으로 구분한다.
  7. 페이지 제목을 확실히 알 수 없으면 앵커 텍스트를 다듬어 쓰고, 그마저 없으면 URL 로 무엇인지 서술한다. 제목을 지어내지 않는다.`

// analyzePrompt builds the extraction prompt; scriptSchema fixes the shape of
// the answer, so this only says what goes into each field. The links are listed
// with their page titles, so the model names exactly those URLs instead of
// re-finding (and possibly missing) them.
func analyzePrompt(script string, links []Link, titles map[string]string) string {
	var b strings.Builder
	b.WriteString(`다음은 팟캐스트 대본(마크다운)입니다. 내용을 읽고 아래 항목을 채우세요.

- title: 대본의 제목. 보통 첫 번째 마크다운 제목(# 또는 ##) 줄의 텍스트. 맨 앞의 'Episode' 라벨은 빼고 회차 식별자부터 쓴다. 예: 'Episode 2i Subversion' → '2i Subversion'.
- id: 제목 맨 앞의 회차 식별자(슬러그). 예: '2h. VCS: ...' → '2h'. 식별자가 없으면 빈 문자열.
- description: 대본 내용을 한국어 2~4문장으로 요약. 청취자에게 이 회차에서 무엇을 다루는지 설명.
`)
	if len(links) == 0 {
		b.WriteString("- references: 대본에 링크가 없으므로 빈 배열.\n")
	} else {
		b.WriteString(`- references: 아래 "링크 목록"의 모든 URL 을 순서 그대로, 하나도 빠짐없이 title 과 url 로 적는다. 목록에 없는 URL 을 추가하지 않는다.

references 의 title 규칙:
`)
		b.WriteString(refTitleRules)
		b.WriteString("\n\n링크 목록 (앵커 텍스트 | URL | 페이지 제목):\n")
		for i, l := range links {
			fmt.Fprintf(&b, "%d. %s | %s | %s\n", i+1, orNone(l.Text), l.URL, orNone(titles[l.URL]))
		}
	}
	b.WriteString("\n대본:\n---\n")
	b.WriteString(script)
	return b.String()
}

func orNone(s string) string {
	if s == "" {
		return "(없음)"
	}
	return s
}

// reconcileRefs maps the model's titles back onto the extracted links: the
// result covers every extracted link exactly once, in document order, no matter
// what the model returned. A link the model skipped falls back to its anchor
// text, then to the URL itself; URLs the model invented are dropped.
func reconcileRefs(links []Link, refs []ScriptRef) []ScriptRef {
	titles := make(map[string]string, len(refs))
	for _, r := range refs {
		u, t := strings.TrimSpace(r.URL), strings.TrimSpace(r.Title)
		if u == "" || t == "" {
			continue
		}
		if _, ok := titles[u]; !ok {
			titles[u] = t
		}
	}
	out := make([]ScriptRef, 0, len(links))
	for _, l := range links {
		title := titles[l.URL]
		if title == "" {
			title = l.Text
		}
		if title == "" {
			title = l.URL
		}
		out = append(out, ScriptRef{Title: title, URL: l.URL})
	}
	return out
}

// scriptTitlePrefixRE matches the "Episode" label scripts put in front of the
// heading ("Episode 2i Subversion"), with any separator that follows it. The
// published title never carries the label — it starts at the episode id
// ("2i. VCS: Subversion") — so it is stripped on import rather than left for
// the author to delete by hand. "Episodes …" is not a match ("\b" needs a
// non-word character after the label).
var scriptTitlePrefixRE = regexp.MustCompile(`(?i)^episode\b[\s.:_\-–—]*`)

// normalizeScriptTitle trims the title the model returned and drops the leading
// "Episode" label. A title that is nothing but the label is kept as-is, since
// stripping it would leave no title at all.
func normalizeScriptTitle(title string) string {
	title = strings.TrimSpace(title)
	stripped := strings.TrimSpace(scriptTitlePrefixRE.ReplaceAllString(title, ""))
	if stripped == "" {
		return title
	}
	return stripped
}
