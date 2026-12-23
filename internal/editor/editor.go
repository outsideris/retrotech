package editor

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/outsideris/retrotech/internal/builder"
	"github.com/outsideris/retrotech/internal/editor/assist"
	"github.com/outsideris/retrotech/internal/llmgateway"
	"github.com/outsideris/retrotech/internal/parser"
)

// assetsFS holds the editor's front-end (index.html, app.js, app.css), embedded
// into the binary so the desktop app ships as a single self-contained server —
// no separate front-end files to locate at runtime.
//
//go:embed assets
var assetsFS embed.FS

// Config configures the editor server.
type Config struct {
	// RepoDir is the RetroTech project root. The editor reads/writes episodes
	// under content/episodes and serves public/ for preview assets.
	RepoDir string
	// GatewaySocket is the llm-gateway socket the Assist calls go to. Empty
	// means LLM_GATEWAY_SOCKET, then ~/.local/state/llm-gateway/gateway.sock.
	GatewaySocket string
}

// Editor serves the episode management UI, its JSON API, and HTML previews.
type Editor struct {
	store     *Store
	drafts    *DraftStore
	publicDir string
	assets    fs.FS
	year      int

	// putObject uploads a local file to the audio bucket under key. It defaults
	// to the wrangler CLI (wranglerPut); tests substitute a fake.
	putObject func(ctx context.Context, key, file string) error
	// audioClient performs the pre-publish enclosure download checks.
	audioClient *http.Client
	// gateway runs every Assist call (internal/editor/assist).
	gateway *llmgateway.Client
}

// New builds an Editor for the given repo. It fails if content/episodes is
// missing, so the server never silently points at the wrong folder.
func New(cfg Config) (*Editor, error) {
	episodesDir := filepath.Join(cfg.RepoDir, "content", "episodes")
	info, err := os.Stat(episodesDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%q doesn't look like the RetroTech repo (missing content/episodes)", cfg.RepoDir)
	}
	sub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		return nil, err
	}
	return &Editor{
		store:       NewStore(episodesDir),
		drafts:      NewDraftStore(filepath.Join(cfg.RepoDir, "content", "drafts")),
		publicDir:   filepath.Join(cfg.RepoDir, "public"),
		assets:      sub,
		year:        time.Now().Year(),
		putObject:   wranglerPut,
		audioClient: &http.Client{},
		gateway:     llmgateway.New(cfg.GatewaySocket),
	}, nil
}

// Handler returns the HTTP handler for the editor:
//
//	GET    /_write/                  UI shell + embedded assets
//	GET    /_write/api/episodes      list
//	POST   /_write/api/episodes      create
//	GET    /_write/api/episodes/{id} load one
//	PUT    /_write/api/episodes/{id} update
//	DELETE /_write/api/episodes/{id} delete
//	POST   /_write/api/preview       render an episode page (no save)
//	POST   /_write/api/audio/upload  upload an mp3 to the R2 audio bucket
//	POST   /_write/api/audio/check   verify an enclosure URL downloads
//	GET    /_write/api/assist/models  tiers and models from llm-gateway
//	POST   /_write/api/assist/run     run a prompt through llm-gateway
//	POST   /_write/api/assist/analyze script → episode metadata via llm-gateway
//	/                                redirect to /_write/, else serve public/
func (e *Editor) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_write/api/episodes", e.handleList)
	mux.HandleFunc("POST /_write/api/episodes", e.handleCreate)
	mux.HandleFunc("GET /_write/api/episodes/{id}", e.handleGet)
	mux.HandleFunc("PUT /_write/api/episodes/{id}", e.handleUpdate)
	mux.HandleFunc("DELETE /_write/api/episodes/{id}", e.handleDelete)
	mux.HandleFunc("POST /_write/api/preview", e.handlePreview)
	mux.HandleFunc("GET /_write/api/drafts", e.handleDraftList)
	mux.HandleFunc("POST /_write/api/drafts", e.handleDraftCreate)
	mux.HandleFunc("GET /_write/api/drafts/{slug}", e.handleDraftGet)
	mux.HandleFunc("PUT /_write/api/drafts/{slug}", e.handleDraftSave)
	mux.HandleFunc("DELETE /_write/api/drafts/{slug}", e.handleDraftDelete)
	mux.HandleFunc("POST /_write/api/drafts/{slug}/publish", e.handleDraftPublish)
	mux.HandleFunc("POST /_write/api/audio/upload", e.handleAudioUpload)
	mux.HandleFunc("POST /_write/api/audio/check", e.handleAudioCheck)
	mux.HandleFunc("GET /_write/api/assist/models", e.handleAssistModels)
	mux.HandleFunc("POST /_write/api/assist/run", e.handleAssistRun)
	mux.HandleFunc("POST /_write/api/assist/analyze", e.handleAssistAnalyze)
	// no-store so an updated app never serves stale UI cached by a previous
	// version on the same loopback origin (the fixed port keeps the origin
	// constant across launches).
	mux.Handle("GET /_write/", noStore(http.StripPrefix("/_write", http.FileServerFS(e.assets))))
	mux.HandleFunc("/", e.handleRoot)
	return ownPagesOnly(mux)
}

// ownPagesOnly refuses requests made by other websites. Listening on loopback
// does not keep them out: the author's browser runs on this Mac too, and any
// page open in it can send requests here. Without the origin check such a page
// could create or publish drafts (a cross-origin POST needs no permission to be
// sent). One whose domain name resolves to 127.0.0.1 is same-origin to the
// browser and could read the drafts as well, but it still names its own domain
// as the Host.
func ownPagesOnly(h http.Handler) http.Handler {
	h = http.NewCrossOriginProtection().Handler(h)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch (&url.URL{Host: r.Host}).Hostname() {
		case "127.0.0.1", "localhost":
			h.ServeHTTP(w, r)
		default:
			writeError(w, http.StatusForbidden, "이 주소로는 에디터를 열 수 없습니다: "+r.Host)
		}
	})
}

// noStore marks a handler's responses uncacheable.
func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func (e *Editor) handleList(w http.ResponseWriter, r *http.Request) {
	list, err := e.store.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (e *Editor) handleGet(w http.ResponseWriter, r *http.Request) {
	form, err := e.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, form)
}

func (e *Editor) handleCreate(w http.ResponseWriter, r *http.Request) {
	form, err := decodeForm(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := e.store.Create(form); err != nil {
		writeStoreError(w, err)
		return
	}
	// Re-read so the response carries what was actually written (the store
	// derives the description of a structured form from its intro).
	saved, err := e.store.Get(form.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (e *Editor) handleUpdate(w http.ResponseWriter, r *http.Request) {
	form, err := decodeForm(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := e.store.Update(r.PathValue("id"), form); err != nil {
		writeStoreError(w, err)
		return
	}
	saved, err := e.store.Get(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (e *Editor) handleDelete(w http.ResponseWriter, r *http.Request) {
	if err := e.store.Delete(r.PathValue("id")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (e *Editor) handleDraftList(w http.ResponseWriter, r *http.Request) {
	list, err := e.drafts.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleDraftCreate makes a new draft. The optional JSON body {"id": "<slug>"}
// turns it into find-or-create: when a draft for that episode id already
// exists, it is returned (200) instead of a new one (201) — so re-importing
// the same script updates one draft rather than creating another each run.
func (e *Editor) handleDraftCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // body is optional; ignore absence
	if req.ID != "" {
		slug, form, ok, err := e.drafts.FindByEpisodeID(req.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if ok {
			writeJSON(w, http.StatusOK, map[string]any{"slug": slug, "form": form})
			return
		}
	}
	slug, form, err := e.drafts.Create()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"slug": slug, "form": form})
}

func (e *Editor) handleDraftGet(w http.ResponseWriter, r *http.Request) {
	form, err := e.drafts.Get(r.PathValue("slug"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, form)
}

func (e *Editor) handleDraftSave(w http.ResponseWriter, r *http.Request) {
	form, err := decodeForm(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := e.drafts.Save(r.PathValue("slug"), form); err != nil {
		writeStoreError(w, err)
		return
	}
	saved, err := e.drafts.Get(r.PathValue("slug"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (e *Editor) handleDraftDelete(w http.ResponseWriter, r *http.Request) {
	if err := e.drafts.Delete(r.PathValue("slug")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDraftPublish promotes a draft to a published episode. The episode id is
// taken from the draft's form, so an invalid or already-used id is a 400/409
// the UI shows; on success the new episode id is returned.
func (e *Editor) handleDraftPublish(w http.ResponseWriter, r *http.Request) {
	id, err := e.drafts.Publish(r.PathValue("slug"), e.store)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// handleAssistModels serves the pickers' choices: the gateway's tiers and the
// models it offers on this Mac. The list is read from the gateway each time,
// so the sidebar never offers a model the gateway does not know.
func (e *Editor) handleAssistModels(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	cat, err := assist.LoadCatalog(ctx, e.gateway)
	if err != nil {
		writeAssistError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

// assistRunTimeoutSec is the gateway's limit for one free-form prompt.
const assistRunTimeoutSec = 180

// writeAssistError maps a failed gateway call to an HTTP response carrying the
// gateway's own message and fix, or how to start a gateway that is off.
func writeAssistError(w http.ResponseWriter, err error) {
	writeError(w, assist.HTTPStatus(err), assist.ErrorMessage(err))
}

// handleAssistRun runs a prompt through the gateway with the chosen tier or
// model and returns its text response.
func (e *Editor) handleAssistRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		assist.Choice
		Prompt string `json:"prompt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := req.Choice.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		writeError(w, http.StatusBadRequest, "empty prompt")
		return
	}
	output, meta, err := assist.RunText(r.Context(), e.gateway, assist.Call{Feature: "run", Choice: req.Choice, Prompt: prompt, TimeoutSec: assistRunTimeoutSec})
	if err != nil {
		writeAssistError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": output, "meta": meta})
}

// handleAssistAnalyze reads a podcast script through the gateway and returns
// the extracted title / id / description plus the script's links titled as
// references, to prefill the episode form.
func (e *Editor) handleAssistAnalyze(w http.ResponseWriter, r *http.Request) {
	var req struct {
		assist.Choice
		Script string `json:"script"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := req.Choice.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	script := strings.TrimSpace(req.Script)
	if script == "" {
		writeError(w, http.StatusBadRequest, "empty script")
		return
	}
	sm, meta, err := assist.AnalyzeScript(r.Context(), e.gateway, req.Choice, script)
	if err != nil {
		writeAssistError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"title":       sm.Title,
		"id":          sm.ID,
		"description": sm.Description,
		"references":  sm.References,
		"meta":        meta,
	})
}

// handlePreview renders the live episode page for the posted form without
// saving it, reusing the production builder so the preview matches the built
// site. Its asset references (/styles.css, /badges/*, /images/*) resolve
// against this server's public/ handler.
func (e *Editor) handlePreview(w http.ResponseWriter, r *http.Request) {
	form, err := decodeForm(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ep := formToEpisode(form)
	if ep.ID == "" {
		ep.ID = "preview"
	}
	html := builder.BuildEpisodePage(ep, builder.Site{Year: e.year})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(html))
}

// handleRoot redirects "/" to the editor and otherwise serves files from
// public/ (the assets a preview page links to).
func (e *Editor) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		http.Redirect(w, r, "/_write/", http.StatusFound)
		return
	}
	http.FileServer(http.Dir(e.publicDir)).ServeHTTP(w, r)
}

// formToEpisode rebuilds a parser.Episode from a form for rendering. It reuses
// composeBody so the preview renders the exact body that would be written.
func formToEpisode(f EpisodeForm) parser.Episode {
	return parser.Episode{
		Frontmatter: parser.Frontmatter{
			Title:           f.Title,
			Date:            f.Date,
			Description:     f.Description,
			Description2:    f.Description2,
			FeedDescription: f.FeedDescription,
			Enclosure:       parser.Enclosure{URL: f.EnclosureURL, Size: f.EnclosureSize},
			Duration:        f.Duration,
			Badges:          f.Badges,
		},
		ID:   f.ID,
		Body: composeBody(f),
	}
}

func decodeForm(r *http.Request) (EpisodeForm, error) {
	var f EpisodeForm
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return EpisodeForm{}, fmt.Errorf("invalid request body: %w", err)
	}
	return f, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// writeStoreError maps store errors to HTTP status codes.
func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidID):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
