package templatic_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/nkapatos/templatic"
	"github.com/nkapatos/templatic/internal/pagestate"
	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/ui"
)

func renderString(t *testing.T, ctx context.Context, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	if err := c.Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

func TestWithPageTokensSeedsAndBoots(t *testing.T) {
	w := live.NewWorld(live.WithKey([]byte("0123456789abcdef0123456789abcdef")))
	open := live.DeclareSessionCell("assistant.open", "")
	var page string
	h := templatic.WithPageTokens(w)(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		templatic.SeedPage(r, open.Seed("open"))
		page = renderString(t, r.Context(), templatic.Boot(templatic.BootOptions{Live: "/live", Assets: "/a"}))
		if templatic.PageToken(r.Context()) == "" {
			t.Fatal("token must be memoized, not empty")
		}
		defer func() {
			if recover() == nil {
				t.Fatal("SeedPage after mint must panic")
			}
		}()
		templatic.SeedPage(r, open.Seed("closed"))
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(page, `"token":"`) {
		t.Fatalf("Boot must carry the ctx token: %s", page)
	}
	if templatic.PageToken(context.Background()) != "" {
		t.Fatal("outside the middleware there is no token")
	}
}

func TestFormForCarriesASubmissionIDPerRender(t *testing.T) {
	w := live.NewWorld(live.WithKey([]byte("0123456789abcdef0123456789abcdef")))
	cmd := live.NewCommand[struct {
		Title string `json:"title"`
	}]("note.add")
	var ids []string
	h := templatic.WithPageTokens(w)(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		page := renderString(t, r.Context(), ui.FormFor(cmd, ui.PostTo("/notes")))
		_, rest, ok := strings.Cut(page, `<input type="hidden" name="_tc_submit" value="`)
		id, _, _ := strings.Cut(rest, `"`)
		if !ok || id == "" {
			t.Fatalf("no submission id: %s", page)
		}
		ids = append(ids, id)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if ids[0] == ids[1] {
		t.Fatal("each render mints its own id")
	}
	if page := renderString(t, context.Background(), ui.FormFor(cmd, ui.PostTo("/notes"))); strings.Contains(page, "_tc_submit") {
		t.Fatalf("outside WithPageTokens there is no id: %s", page)
	}
}

func TestAppStack(t *testing.T) {
	var sawTokens, sawAssets bool
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps := pagestate.From(r.Context())
		sawTokens = ps != nil && ps.Tokens != nil
		sawAssets = ps != nil && ps.Manifests != nil
	})
	for _, tc := range []struct {
		name           string
		world          *live.World
		src            *templatic.ManifestSource
		tokens, assets bool
	}{
		{"full", live.NewWorld(), &templatic.ManifestSource{}, true, true},
		{"bare", nil, nil, false, false},
	} {
		templatic.App(tc.world, tc.src, inner).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		if sawTokens != tc.tokens || sawAssets != tc.assets {
			t.Fatalf("%s: tokens=%v assets=%v", tc.name, sawTokens, sawAssets)
		}
	}
}

func TestMiddlewareCompositionMatchesApp(t *testing.T) {
	var sawTokens, sawAssets bool
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps := pagestate.From(r.Context())
		sawTokens = ps != nil && ps.Tokens != nil
		sawAssets = ps != nil && ps.Manifests != nil
	})
	w, src := live.NewWorld(), &templatic.ManifestSource{}
	for name, h := range map[string]http.Handler{
		"composed": templatic.WithAssets(src)(templatic.WithPageTokens(w)(inner)),
		"App":      templatic.App(w, src, inner),
	} {
		sawTokens, sawAssets = false, false
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		if !sawTokens || !sawAssets {
			t.Fatalf("%s: tokens=%v assets=%v", name, sawTokens, sawAssets)
		}
	}
}

func TestAppAnswersFormRedirectForTheRuntime(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /room", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/room/1", http.StatusSeeOther)
	})
	h := templatic.App(nil, nil, mux)

	js := httptest.NewRequest("POST", "/room", nil)
	js.Header.Set(live.FormHeader, "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, js)
	if rec.Code != http.StatusOK || rec.Header().Get(live.RedirectHeader) != "/room/1" {
		t.Fatalf("runtime post got %d %q, want 200 with %s", rec.Code, rec.Header().Get(live.RedirectHeader), live.RedirectHeader)
	}

	plain := httptest.NewRecorder()
	h.ServeHTTP(plain, httptest.NewRequest("POST", "/room", nil))
	if plain.Code != http.StatusSeeOther || plain.Header().Get("Location") != "/room/1" {
		t.Fatalf("plain post got %d %q, want 303 to /room/1", plain.Code, plain.Header().Get("Location"))
	}
}
