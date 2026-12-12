package site

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const radsMarker = "private gallery page"

func radsGet(t *testing.T, path, pass string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if pass != "" {
		req.SetBasicAuth("rads", pass)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// withRADS points the area at a temp gallery: index, a sub-folder page, an
// image, a folder without an index, and a dotfile.
func withRADS(t *testing.T, pass string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"index.html":           radsMarker,
		"posters/index.html":   "posters " + radsMarker,
		"posters/a.svg":        "<svg/>",
		"empty/readme.txt":     "no index here",
		".secret":              "dotfile",
		"posters/.hidden.html": "dotfile",
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	savedPass, savedDir := radsPass, radsDir
	radsPass, radsDir = pass, dir
	t.Cleanup(func() { radsPass, radsDir = savedPass, savedDir })
}

func TestRADSDisabledWithoutPassword(t *testing.T) {
	withRADS(t, "")
	if got := radsGet(t, "/rads/", "anything").Code; got != http.StatusNotFound {
		t.Errorf("no password configured: status %d, want 404", got)
	}
}

func TestRADSDisabledWithoutDir(t *testing.T) {
	withRADS(t, "s3cret")
	radsDir = ""
	if got := radsGet(t, "/rads/", "s3cret").Code; got != http.StatusNotFound {
		t.Errorf("no RADS_DIR: status %d, want 404", got)
	}
}

func TestRADSNeedsPassword(t *testing.T) {
	withRADS(t, "s3cret")
	for _, p := range []string{"/rads/", "/rads/posters/", "/rads/posters/a.svg"} {
		for _, pass := range []string{"", "wrong"} {
			rec := radsGet(t, p, pass)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s with %q: status %d, want 401", p, pass, rec.Code)
			}
			if !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Basic") {
				t.Errorf("%s with %q: missing Basic challenge", p, pass)
			}
			if strings.Contains(rec.Body.String(), radsMarker) {
				t.Errorf("%s with %q: content leaked", p, pass)
			}
		}
	}
}

func TestRADSServesWithPassword(t *testing.T) {
	withRADS(t, "s3cret")
	for p, want := range map[string]string{"/rads/": radsMarker, "/rads/posters/": "posters " + radsMarker, "/rads/posters/a.svg": "<svg/>"} {
		rec := radsGet(t, p, "s3cret")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: status %d body %q, want 200 with %q", p, rec.Code, rec.Body.String(), want)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("%s: Cache-Control = %q, want no-store", p, cc)
		}
	}
	redirects := map[string]string{"/rads": "/rads/", "/rads/posters": "/rads/posters/", "/rads/posters/index.html": "./"}
	for p, loc := range redirects {
		pass := "s3cret"
		if p == "/rads" {
			pass = ""
		}
		rec := radsGet(t, p, pass)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != loc {
			t.Errorf("%s: status %d to %q, want 301 to %q", p, rec.Code, rec.Header().Get("Location"), loc)
		}
	}
}

func TestRADSHidesListingsDotfilesAndMissing(t *testing.T) {
	withRADS(t, "s3cret")
	for _, p := range []string{"/rads/empty/", "/rads/.secret", "/rads/posters/.hidden.html", "/rads/missing.png"} {
		if got := radsGet(t, p, "s3cret").Code; got != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, got)
		}
	}
}

func TestRADSStaysInsideDir(t *testing.T) {
	withRADS(t, "s3cret")
	for _, p := range []string{"/rads/../go.mod", "/rads/%2e%2e/go.mod", "/rads/posters/../../site.go"} {
		rec := radsGet(t, p, "s3cret")
		if rec.Code == http.StatusOK {
			t.Errorf("%s: served a file outside RADS_DIR", p)
		}
	}
}
