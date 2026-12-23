package assist

import (
	"context"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The analysis runs without web access, so on its own the model names a link
// from the URL and what it remembers. Reading each page's <title> here first
// gives it something to go on: for 40 links of episode 2i whose anchor text said
// nothing, 21 titles instead of 6 came out as published (2026-12-23).
const (
	titleWorkers  = 8                // pages read at once
	titleTimeout  = 9 * time.Second  // for one page
	titleBudget   = 45 * time.Second // for all of them; an import should not hang on slow sites
	titleMaxBytes = 1 << 20          // read of one page; the title is near the top
	titleMaxRunes = 300
)

var titleRE = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// pageTitles returns the titles of the linked pages, by URL. It is best effort:
// a page that cannot be read in time, has no title, or is not in UTF-8 is simply
// missing, and the model then works from the anchor text and the URL.
func pageTitles(ctx context.Context, links []Link) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, titleBudget)
	defer cancel()
	client := &http.Client{Timeout: titleTimeout}
	titles := make(map[string]string, len(links))
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, titleWorkers)
	for _, l := range links {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if title := pageTitle(ctx, client, l.URL); title != "" {
				mu.Lock()
				titles[l.URL] = title
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return titles
}

func pageTitle(ctx context.Context, client *http.Client, url string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	// Many sites refuse Go's own User-Agent. This one names neither the project
	// nor its author.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; link-title)")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, titleMaxBytes)) // what arrived is enough
	m := titleRE.FindSubmatch(body)
	if m == nil || !utf8.Valid(m[1]) {
		return ""
	}
	// One line, so a title cannot break up the prompt's link list.
	title := strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " ")
	if runes := []rune(title); len(runes) > titleMaxRunes {
		title = string(runes[:titleMaxRunes])
	}
	return title
}
