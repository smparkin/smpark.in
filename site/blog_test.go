package site

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func blogGet(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// withBlog points the blog at a temp folder holding these files.
func withBlog(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	saved := blogDir
	blogDir = dir
	t.Cleanup(func() { blogDir = saved })
}

func postMD(title, date, body string) string {
	return "---\ntitle: " + title + "\ndate: " + date + "\n---\n" + body
}

func TestBlogDisabledWithoutDir(t *testing.T) {
	saved := blogDir
	blogDir = ""
	t.Cleanup(func() { blogDir = saved })
	for _, p := range []string{"/mf/", "/mf/anything/", "/mf/anything/a.jpg"} {
		if got := blogGet(t, p).Code; got != http.StatusNotFound {
			t.Errorf("%s with no BLOG_DIR: status %d, want 404", p, got)
		}
	}
}

func TestBlogEmptyBeforeFirstDeploy(t *testing.T) {
	saved := blogDir
	blogDir = filepath.Join(t.TempDir(), "not-deployed-yet")
	t.Cleanup(func() { blogDir = saved })
	rec := blogGet(t, "/mf/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Nothing here yet") {
		t.Errorf("missing BLOG_DIR folder: status %d, want 200 with an empty list", rec.Code)
	}
}

func TestBlogIndexListsNewestFirst(t *testing.T) {
	withBlog(t, map[string]string{
		"older/index.md":    postMD("Older post", "2026-11-30", "x"),
		"newer/index.md":    postMD("Newer post", "2026-12-14", "x"),
		"broken/index.md":   "no front matter",
		"nodate/index.md":   "---\ntitle: No date\n---\nx",
		"untitled/index.md": "---\ndate: 2026-12-01\n---\nx",
		"photos/a.jpg":      "not a post",
		".hidden/index.md":  postMD("Hidden post", "2026-12-20", "x"),
	})
	rec := blogGet(t, "/mf/")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	newer, older := strings.Index(body, "Newer post"), strings.Index(body, "Older post")
	if newer < 0 || older < 0 || newer > older {
		t.Errorf("want Newer post before Older post, got:\n%s", body)
	}
	for _, s := range []string{"No date", "Hidden post", "photos"} {
		if strings.Contains(body, s) {
			t.Errorf("index lists %q", s)
		}
	}
	if !strings.Contains(body, `<a href="/mf/untitled/">December 1, 2026</a>`) || strings.Contains(body, "Dec 1, 2026") {
		t.Errorf("untitled post should be listed by its date, once")
	}
	if !strings.Contains(body, `href="/mf/newer/"`) {
		t.Errorf("index missing link to /mf/newer/")
	}
}

func TestBlogIsUnlisted(t *testing.T) {
	withBlog(t, map[string]string{"p/index.md": postMD("P", "2026-12-14", "x"), "p/a.jpg": "jpg"})
	for _, p := range []string{"/mf/", "/mf/p/", "/mf/p/a.jpg", "/mf/missing/"} {
		if got := blogGet(t, p).Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
			t.Errorf("%s: X-Robots-Tag = %q, want noindex", p, got)
		}
	}
	for _, name := range []string{"home.html", "resume.html"} {
		var buf strings.Builder
		if err := templates.ExecuteTemplate(&buf, name, yearData()); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), "/mf") {
			t.Errorf("%s links to the blog", name)
		}
	}
}

func TestBlogPostRendersMarkdown(t *testing.T) {
	withBlog(t, map[string]string{
		"ski/index.md": postMD(`"Skiing: day two"`, "2026-12-14",
			"## Lifts\n\n![lift](lift.jpg)\n\n**fast** <script>alert(1)</script>\n"),
		"ski/lift.jpg": "jpeg bytes",
	})
	rec := blogGet(t, "/mf/ski/")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	for _, want := range []string{"<title>Skiing: day two — Stephen Parkinson</title>", "<h2>Lifts</h2>", `<img src="lift.jpg" alt="lift">`, "<strong>fast</strong>", "December 14, 2026"} {
		if !strings.Contains(body, want) {
			t.Errorf("post missing %q", want)
		}
	}
	if strings.Contains(body, "<script>") {
		t.Errorf("post passed raw HTML through")
	}

	if rec := blogGet(t, "/mf/ski/lift.jpg"); rec.Code != http.StatusOK || rec.Body.String() != "jpeg bytes" {
		t.Errorf("photo: status %d body %q", rec.Code, rec.Body.String())
	}
}

func TestBlogUntitledPostUsesDate(t *testing.T) {
	withBlog(t, map[string]string{"d/index.md": "---\ndate: 2026-12-14\n---\nhello"})
	body := blogGet(t, "/mf/d/").Body.String()
	if !strings.Contains(body, "<h1>December 14, 2026</h1>") || !strings.Contains(body, "<title>December 14, 2026 — Stephen Parkinson</title>") {
		t.Errorf("untitled post should use the date as its heading:\n%s", body)
	}
	if strings.Count(body, "December 14, 2026") != 2 {
		t.Errorf("untitled post shows the date more than in <title> and <h1>")
	}
}

func TestBlogOldPathRedirects(t *testing.T) {
	withBlog(t, map[string]string{"ski/index.md": postMD("Ski", "2026-12-14", "x")})
	for p, loc := range map[string]string{"/blog": "/mf/", "/blog/": "/mf/", "/blog/ski/": "/mf/ski/", "/blog/ski/lift.jpg": "/mf/ski/lift.jpg"} {
		rec := blogGet(t, p)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != loc {
			t.Errorf("%s: status %d to %q, want 301 to %q", p, rec.Code, rec.Header().Get("Location"), loc)
		}
	}
}

func TestBlogRedirects(t *testing.T) {
	withBlog(t, map[string]string{"ski/index.md": postMD("Ski", "2026-12-14", "x")})
	for p, loc := range map[string]string{"/mf": "/mf/", "/mf/ski": "/mf/ski/"} {
		rec := blogGet(t, p)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != loc {
			t.Errorf("%s: status %d to %q, want 301 to %q", p, rec.Code, rec.Header().Get("Location"), loc)
		}
	}
}

func TestBlogHidesSourceDotfilesListingsAndMissing(t *testing.T) {
	withBlog(t, map[string]string{
		"ski/index.md":      postMD("Ski", "2026-12-14", "x"),
		"ski/.notes":        "dotfile",
		"ski/sub/a.jpg":     "nested",
		".git/config":       "git",
		"broken/index.md":   "no front matter",
		"broken/photo.jpg":  "jpg",
		"nopost/readme.txt": "no index",
	})
	for _, p := range []string{"/mf/ski/index.md", "/mf/ski/.notes", "/mf/ski/sub/", "/mf/.git/config", "/mf/broken/", "/mf/nopost/", "/mf/missing/", "/mf/ski/missing.jpg"} {
		if got := blogGet(t, p).Code; got != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", p, got)
		}
	}
	if got := blogGet(t, "/mf/ski/sub/a.jpg").Code; got != http.StatusOK {
		t.Errorf("nested photo: status %d, want 200", got)
	}
}

func TestBlogStaysInsideDir(t *testing.T) {
	withBlog(t, map[string]string{"ski/index.md": postMD("Ski", "2026-12-14", "x")})
	for _, p := range []string{"/mf/../go.mod", "/mf/%2e%2e/go.mod", "/mf/ski/../../site.go", "/mf/ski/%2e%2e/%2e%2e/site.go"} {
		if rec := blogGet(t, p); rec.Code == http.StatusOK {
			t.Errorf("%s: served a file outside BLOG_DIR", p)
		}
	}
}

// The sample post in testdata documents the format, so make sure it stays valid.
func TestBlogSamplePost(t *testing.T) {
	saved := blogDir
	blogDir = "testdata/blog"
	t.Cleanup(func() { blogDir = saved })
	for _, p := range []string{"/mf/", "/mf/2026-12-14-example-weekends/", "/mf/2026-12-14-example-weekends/trail.svg"} {
		if got := blogGet(t, p).Code; got != http.StatusOK {
			t.Errorf("%s: status %d, want 200", p, got)
		}
	}
}
