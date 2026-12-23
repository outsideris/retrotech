package assist

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPageTitles(t *testing.T) {
	mux := http.NewServeMux()
	for path, body := range map[string]string{
		"/plain":    "<html><head><title>Git</title></head>",
		"/messy":    "<HEAD>\n<TITLE lang=en>\n  Fork Yeah! &amp;\n\tthe&nbsp;rest \n</TITLE>",
		"/none":     "<h1>No title</h1>",
		"/blank":    "<title> </title>",
		"/euc-kr":   "<title>\xc7\xd1\xb1\xdb</title>", // 한글 in EUC-KR
		"/long":     "<title>" + strings.Repeat("가", 1000) + "</title>",
		"/too-deep": strings.Repeat("x", titleMaxBytes) + "<title>Late</title>",
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if ua := r.UserAgent(); strings.Contains(ua, "Go-http-client") || strings.Contains(strings.ToLower(ua), "retrotech") {
				t.Errorf("User-Agent = %q", ua)
			}
			io.WriteString(w, body)
		})
	}
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/plain", http.StatusFound) })
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, "<title>Not Found</title>")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	links := []Link{{URL: "http://127.0.0.1:1/refused"}, {URL: "http://%zz/invalid"}}
	for _, p := range []string{"/plain", "/messy", "/none", "/blank", "/euc-kr", "/long", "/too-deep", "/moved", "/gone"} {
		links = append(links, Link{URL: srv.URL + p})
	}
	want := map[string]string{
		srv.URL + "/plain": "Git",
		srv.URL + "/messy": "Fork Yeah! & the rest",
		srv.URL + "/long":  strings.Repeat("가", titleMaxRunes),
		srv.URL + "/moved": "Git",
	}
	if got := pageTitles(t.Context(), links); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// A site that never answers costs its own title, not the import: the others
// arrive, and the caller is not kept waiting past its limit.
func TestPageTitlesGivesUpOnASlowSite(t *testing.T) {
	var now, most atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n := now.Add(1); n > most.Load() {
			most.Store(n)
		}
		defer now.Add(-1)
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		time.Sleep(5 * time.Millisecond)
		io.WriteString(w, "<title>"+r.URL.Path+"</title>")
	}))
	defer srv.Close()
	links := []Link{{URL: srv.URL + "/slow"}}
	for _, p := range strings.Split("abcdefghijklmnopqrstuvwxyz", "") {
		links = append(links, Link{URL: srv.URL + "/" + p})
	}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	got := pageTitles(ctx, links)
	if len(got) != 26 || got[srv.URL+"/slow"] != "" {
		t.Errorf("got %d titles: %v", len(got), got)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %s", d)
	}
	if m := most.Load(); m > titleWorkers {
		t.Errorf("%d pages were read at once, want at most %d", m, titleWorkers)
	}
}
