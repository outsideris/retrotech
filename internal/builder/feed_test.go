package builder

import (
	"encoding/xml"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/outsideris/retrotech/internal/parser"
)

// update rewrites the format golden and adds newly published episodes to the
// record of published items. It never changes an item already recorded:
//
//	go test ./internal/builder -run 'Golden|Contract' -update
var update = flag.Bool("update", false, "rewrite the feed golden and record new published items")

const testSiteURL = "https://retrotech.outsider.dev"

// TestBuildFeedMatchesGolden pins the feed's exact bytes for the fixed episodes
// in testdata/episodes, going the whole way from a directory of markdown files
// to the XML. They cover the shapes real episodes have: folded and plain titles,
// unpadded dates, description2, stored feedDescription, chapters, two episodes
// on one date. Live episodes are not in it, so publishing or editing one cannot
// fail this test — only a change to the feed's format can, and an intended one
// is accepted with -update and reviewed in the diff.
func TestBuildFeedMatchesGolden(t *testing.T) {
	const goldenPath = "testdata/feed.golden.xml"
	eps, err := parser.LoadEpisodes("testdata/episodes")
	if err != nil {
		t.Fatal(err)
	}
	got := string(BuildFeed(eps, FeedConfig{SiteURL: testSiteURL}, time.Date(2026, 9, 21, 3, 4, 5, 0, time.UTC)))
	if *update {
		if err := os.WriteFile(goldenPath, []byte(got), 0644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	want := string(golden)
	if got == want {
		return
	}

	// Report the first divergence with surrounding context.
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}
	t.Fatalf("feed mismatch at byte %d (got %d bytes, want %d bytes)\n--- got  ---\n%q\n--- want ---\n%q",
		i, len(got), len(want), context(got, i), context(want, i))
}

// publishedItem is what a podcast app keys an episode on. Changing any of it
// once the episode is out makes apps list it twice, download it again or move
// it in time.
type publishedItem struct{ GUID, PubDate, EnclosureURL, EnclosureLength string }

func (p publishedItem) line() string {
	return strings.Join([]string{p.GUID, p.PubDate, p.EnclosureURL, p.EnclosureLength}, "\t")
}

// TestPublishedItemsKeepTheirContract compares the feed built from the live
// episodes with testdata/published-items.tsv, the record of what subscribers
// already have. Every recorded episode must still be there with the same guid,
// pubDate and enclosure. Anything else — a new episode, a corrected title or
// description, chapters — is not part of that contract and passes, so
// publishing needs no change here. A new episode is protected once it is in the
// record, which -update takes care of.
func TestPublishedItemsKeepTheirContract(t *testing.T) {
	const recordPath = "testdata/published-items.tsv"
	eps, err := parser.LoadEpisodes("../../content/episodes")
	if err != nil {
		t.Fatal(err)
	}
	items := feedItems(t, BuildFeed(eps, FeedConfig{SiteURL: testSiteURL}, time.Now()))
	live := make(map[string]publishedItem, len(items))
	for _, it := range items {
		live[it.GUID] = it
	}

	data, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	record := string(data)
	if *update {
		// The feed is newest-first; the record grows at the end.
		for i := len(items) - 1; i >= 0; i-- {
			if !strings.Contains(record, "\n"+items[i].GUID+"\t") {
				record += items[i].line() + "\n"
			}
		}
		if err := os.WriteFile(recordPath, []byte(record), 0644); err != nil {
			t.Fatal(err)
		}
	}

	recorded := 0
	for _, line := range strings.Split(record, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		recorded++
		guid, _, _ := strings.Cut(line, "\t")
		it, ok := live[guid]
		if !ok {
			t.Errorf("a published episode is gone from the feed:\n  %s", line)
		} else if it.line() != line {
			t.Errorf("a published episode changed for subscribers:\n  now:       %s\n  published: %s", it.line(), line)
		}
		delete(live, guid)
	}
	if recorded == 0 {
		t.Fatalf("%s records no episodes", recordPath)
	}
	for guid := range live {
		t.Logf("not in the record yet, so not protected: %s (add it with -update)", guid)
	}
}

// feedItems reads the contract fields back out of a built feed.
func feedItems(t *testing.T, feed []byte) []publishedItem {
	t.Helper()
	var doc struct {
		Items []struct {
			GUID      string `xml:"guid"`
			PubDate   string `xml:"pubDate"`
			Enclosure struct {
				URL    string `xml:"url,attr"`
				Length string `xml:"length,attr"`
			} `xml:"enclosure"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(feed, &doc); err != nil {
		t.Fatalf("the feed is not valid XML: %v", err)
	}
	out := make([]publishedItem, len(doc.Items))
	for i, it := range doc.Items {
		out[i] = publishedItem{it.GUID, it.PubDate, it.Enclosure.URL, it.Enclosure.Length}
	}
	return out
}

// Chapters must surface in the feed two ways — a <podcast:chapters> link (with
// the namespace declared) for Podcasting 2.0 apps, and plain "MM:SS title"
// lines appended to the description for apps that auto-link timestamps — while
// episodes without chapters stay untouched.
func TestBuildFeedWithChapters(t *testing.T) {
	withChapters := parser.Episode{
		ID: "2h",
		Frontmatter: parser.Frontmatter{
			Title:       "2h. Test",
			Date:        "2026/07/01",
			Description: "요약.\n",
			Author:      "Outsider",
			Chapters: []parser.Chapter{
				{Start: "00:00", Title: "인트로"},
				{Start: "03:15", Title: "본론"},
			},
		},
	}
	plain := parser.Episode{
		ID: "2g",
		Frontmatter: parser.Frontmatter{
			Title:       "2g. Plain",
			Date:        "2026/03/07",
			Description: "요약",
			Author:      "Outsider",
		},
	}

	feed := string(BuildFeed([]parser.Episode{withChapters, plain}, FeedConfig{SiteURL: testSiteURL}, time.Now()))

	if !strings.Contains(feed, `xmlns:podcast="https://podcastindex.org/namespace/1.0"`) {
		t.Error("feed missing podcast namespace declaration")
	}
	if !strings.Contains(feed, `<podcast:chapters url="https://retrotech.outsider.dev/episodes/2h.chapters.json" type="application/json+chapters"/>`) {
		t.Error("feed missing <podcast:chapters> for the chaptered episode")
	}
	if !strings.Contains(feed, "<p>요약.</p><p>00:00 인트로<br/>03:15 본론</p>") {
		t.Error("feed description missing appended chapter timestamp lines")
	}
	if strings.Count(feed, "podcast:chapters") != 1 {
		t.Error("<podcast:chapters> leaked into the chapterless episode")
	}
}

// Podcast apps render <description> as HTML, so the plain source text has to be
// marked up: without it every newline collapses and the whole description shows
// as one paragraph (what Apple Podcasts did to the description2 block).
func TestDescriptionHTML(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "single newlines become <br/> inside one paragraph",
			in:   "첫 문장.\n둘째 문장.",
			want: "<p>첫 문장.<br/>둘째 문장.</p>",
		},
		{
			name: "a blank line starts a new paragraph",
			in:   "요약.\n\n레퍼런스는 홈페이지 참고:",
			want: "<p>요약.</p><p>레퍼런스는 홈페이지 참고:</p>",
		},
		{
			name: "runs of blank lines collapse to one paragraph break",
			in:   "가.\n\n\n나.",
			want: "<p>가.</p><p>나.</p>",
		},
		{
			name: "leading and trailing newlines are dropped",
			in:   "\n요약.\n",
			want: "<p>요약.</p>",
		},
		{
			name: "bare URLs become anchors",
			in:   "레퍼런스는 홈페이지 참고:\nhttps://retrotech.outsider.dev/episodes/2h",
			want: `<p>레퍼런스는 홈페이지 참고:<br/><a href="https://retrotech.outsider.dev/episodes/2h">https://retrotech.outsider.dev/episodes/2h</a></p>`,
		},
		{
			name: "sentence punctuation stays outside the anchor",
			in:   "자세히는 https://example.com/a 를 보세요.",
			want: `<p>자세히는 <a href="https://example.com/a">https://example.com/a</a> 를 보세요.</p>`,
		},
		{
			name: "markup characters in the text are escaped",
			in:   "Q&A <태그> 이야기",
			want: "<p>Q&amp;A &lt;태그&gt; 이야기</p>",
		},
		{
			name: "an ampersand in a URL is escaped in both href and text",
			in:   "https://example.com/?a=1&b=2",
			want: `<p><a href="https://example.com/?a=1&amp;b=2">https://example.com/?a=1&amp;b=2</a></p>`,
		},
		{
			name: "empty text yields no markup",
			in:   "",
			want: "",
		},
	}
	for _, tt := range tests {
		if got := DescriptionHTML(tt.in); got != tt.want {
			t.Errorf("%s: DescriptionHTML(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

// The description ships inside CDATA, so the HTML must survive unescaped by the
// XML layer — an app reading the feed gets the tags, not "&lt;p&gt;".
func TestFeedItemDescriptionIsHTMLInsideCDATA(t *testing.T) {
	ep := parser.Episode{
		ID: "2h",
		Frontmatter: parser.Frontmatter{
			Title:        "2h. Test",
			Date:         "2026/07/01",
			Description:  "첫 문장.\n둘째 문장.\n",
			Description2: "레퍼런스는 홈페이지 참고:\nhttps://retrotech.outsider.dev/episodes/2h\n",
			Author:       "Outsider",
		},
	}
	feed := string(BuildFeed([]parser.Episode{ep}, FeedConfig{SiteURL: testSiteURL}, time.Now()))

	// description carries a trailing newline and feedDescription joins the two
	// fields with another, so description2 lands in its own paragraph.
	want := `<description><![CDATA[<p>첫 문장.<br/>둘째 문장.</p><p>레퍼런스는 홈페이지 참고:<br/>` +
		`<a href="https://retrotech.outsider.dev/episodes/2h">https://retrotech.outsider.dev/episodes/2h</a></p>]]></description>`
	if !strings.Contains(feed, want) {
		t.Errorf("item description is not the expected HTML:\nwant substring: %s", want)
	}
	if strings.Contains(feed, "&lt;p&gt;") {
		t.Error("description HTML was escaped instead of shipped raw inside CDATA")
	}
}

// An episode file may carry the feed HTML itself (the editor writes it so the
// markdown shows what subscribers receive); then it ships verbatim and the
// plain description fields are not converted again.
func TestFeedUsesStoredFeedDescription(t *testing.T) {
	ep := parser.Episode{
		ID: "2h",
		Frontmatter: parser.Frontmatter{
			Title:           "2h. Test",
			Date:            "2026/07/01",
			Description:     "이 값은 쓰이지 않아야 한다.\n",
			Description2:    "이것도 마찬가지.\n",
			FeedDescription: "<p>저장된 <b>HTML</b> 그대로.</p>\n",
			Author:          "Outsider",
		},
	}
	feed := string(BuildFeed([]parser.Episode{ep}, FeedConfig{SiteURL: testSiteURL}, time.Now()))

	if !strings.Contains(feed, "<description><![CDATA[<p>저장된 <b>HTML</b> 그대로.</p>]]></description>") {
		t.Error("stored feedDescription was not shipped verbatim")
	}
	if strings.Contains(feed, "이 값은 쓰이지 않아야 한다") {
		t.Error("plain description leaked into the feed alongside the stored HTML")
	}
}

// Chapters live in their own frontmatter list, so the builder appends them even
// when the episode carries stored feed HTML — a chapter edit must not require
// regenerating that field.
func TestFeedAppendsChaptersToStoredFeedDescription(t *testing.T) {
	ep := parser.Episode{
		ID: "2h",
		Frontmatter: parser.Frontmatter{
			Title:           "2h. Test",
			Date:            "2026/07/01",
			FeedDescription: "<p>저장된 HTML.</p>\n",
			Author:          "Outsider",
			Chapters:        []parser.Chapter{{Start: "00:00", Title: "인트로"}},
		},
	}
	feed := string(BuildFeed([]parser.Episode{ep}, FeedConfig{SiteURL: testSiteURL}, time.Now()))

	if !strings.Contains(feed, "<p>저장된 HTML.</p><p>00:00 인트로</p>") {
		t.Error("chapter lines were not appended to the stored feed HTML")
	}
}

// Without any chaptered episode the feed must not change at all — no podcast
// namespace, no chapter lines. (The golden test pins the full byte form; this
// pins the reason it still passes.)
func TestBuildFeedWithoutChaptersUnchanged(t *testing.T) {
	ep := parser.Episode{
		ID: "2g",
		Frontmatter: parser.Frontmatter{
			Title:       "2g. Plain",
			Date:        "2026/03/07",
			Description: "요약",
			Author:      "Outsider",
		},
	}
	feed := string(BuildFeed([]parser.Episode{ep}, FeedConfig{SiteURL: testSiteURL}, time.Now()))
	if strings.Contains(feed, "xmlns:podcast") {
		t.Error("chapterless feed must not declare the podcast namespace")
	}
	if strings.Contains(feed, "podcast:chapters") {
		t.Error("chapterless feed must not emit <podcast:chapters>")
	}
}

func context(s string, i int) string {
	a, b := i-100, i+100
	if a < 0 {
		a = 0
	}
	if b > len(s) {
		b = len(s)
	}
	return s[a:b]
}
