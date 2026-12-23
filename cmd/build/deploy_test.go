package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The deploy script starts the build as `go run ./cmd/build`. In these tests
// that is this test binary, acting as the build command.
func TestMain(m *testing.M) {
	if os.Getenv("RUN_SITE_BUILD") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type deployment struct {
	code   int
	output string
	pages  map[string]string // HTML by path, e.g. dist/index.html
	notice map[string]string // the notification's fields
}

// deploy runs scripts/cf-build.sh the way Cloudflare Pages does, on a copy of
// the site. Its `go test` passes, and its `go run ./cmd/build` runs the shell
// command build, where $SITE_BUILD is the real build.
func deploy(t *testing.T, branch, build string) deployment {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"content/episodes", "public", "scripts"} {
		if err := os.CopyFS(filepath.Join(dir, name), os.DirFS(filepath.Join("../..", name))); err != nil {
			t.Fatal(err)
		}
	}

	bin := t.TempDir()
	goCommand := "#!/bin/sh\ncase $1 in\ntest) exit 0 ;;\nrun) " + build + " ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(goCommand), 0o755); err != nil {
		t.Fatal(err)
	}
	siteBuild, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	d := deployment{pages: map[string]string{}, notice: map[string]string{}}
	inbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&d.notice); err != nil {
			t.Errorf("reading the notification: %v", err)
		}
	}))
	t.Cleanup(inbox.Close)

	cmd := exec.Command("bash", "scripts/cf-build.sh")
	cmd.Dir = dir
	// Only PATH comes from outside. During a real deploy these tests run with the
	// real notification address and secret in the environment.
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"SITE_BUILD=" + siteBuild,
		"RUN_SITE_BUILD=1",
		"ANALYTICS_ID=G-SETELSEWHERE",
		"CF_PAGES_BRANCH=" + branch,
		"DEPLOY_WEBHOOK_URL=" + inbox.URL,
		"DEPLOY_WEBHOOK_TOKEN=test",
	}
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	inbox.Close() // waits for the request, so the notice is complete
	d.code, d.output = cmd.ProcessState.ExitCode(), string(out)

	err = filepath.WalkDir(filepath.Join(dir, "dist"), func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".html" {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		html, err := os.ReadFile(path)
		d.pages[name] = string(html)
		return err
	})
	if err != nil {
		t.Fatalf("reading the built pages: %v\n%s", err, d.output)
	}
	return d
}

// The site ran without GA4 from June to December 2026: its id was a Cloudflare
// variable that nobody had entered, and every build still passed.
func TestProductionDeployHasGA4OnEveryPage(t *testing.T) {
	d := deploy(t, "main", `exec "$SITE_BUILD"`)
	if d.code != 0 {
		t.Fatalf("exit code %d, want 0:\n%s", d.code, d.output)
	}
	for _, name := range []string{"dist/index.html", "dist/episodes.html", "dist/404.html", "dist/episodes/1a.html"} {
		if d.pages[name] == "" {
			t.Errorf("%s was not built", name)
		}
	}
	for name, html := range d.pages {
		for _, want := range []string{
			`<script async src="https://www.googletagmanager.com/gtag/js?id=G-PVJ12C7HR6"></script>`,
			`gtag('config','G-PVJ12C7HR6');`,
		} {
			if n := strings.Count(html, want); n != 1 {
				t.Errorf("%s has %s %d times, want once", name, want, n)
			}
		}
	}
	if d.notice["status"] != "success" || d.notice["environment"] != "production" {
		t.Errorf("notification = %v, want a production success", d.notice)
	}
}

func TestProductionDeployWithoutGA4IsRefused(t *testing.T) {
	for name, tc := range map[string]struct{ build, missing string }{
		"no page has it":   {`unset ANALYTICS_ID; exec "$SITE_BUILD"`, "dist/index.html"},
		"one page lost it": {`"$SITE_BUILD" && echo '<p>404</p>' > dist/404.html`, "dist/404.html"},
	} {
		t.Run(name, func(t *testing.T) {
			d := deploy(t, "main", tc.build)
			if d.code == 0 {
				t.Errorf("exit code 0, want the deploy refused")
			}
			if !strings.Contains(d.output, tc.missing) {
				t.Errorf("the log does not name %s:\n%s", tc.missing, d.output)
			}
			if d.notice["status"] != "failed" || d.notice["message"] != "GA4 check failed (exit 1)" {
				t.Errorf("notification = %v, want a failed GA4 check", d.notice)
			}
		})
	}
}

func TestOtherBuildsHaveNoGA4(t *testing.T) {
	for name, branch := range map[string]string{"preview": "some-branch", "local": ""} {
		t.Run(name, func(t *testing.T) {
			d := deploy(t, branch, `exec "$SITE_BUILD"`)
			if d.code != 0 {
				t.Fatalf("exit code %d, want 0:\n%s", d.code, d.output)
			}
			for name, html := range d.pages {
				if strings.Contains(html, "googletagmanager") || strings.Contains(html, "gtag(") {
					t.Errorf("%s has analytics", name)
				}
			}
		})
	}
}
