package site

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// The blog is unlisted: it isn't linked from the nav and every response says
// noindex, so it's only reachable by its link. Like RADS, its posts aren't in
// this repo or the image. They're read at request time from BLOG_DIR, a
// read-only mount on the host that a separate posts repo deploys into.
// Without BLOG_DIR, the blog doesn't exist and every path under it is a 404.
//
// Each post is a folder holding index.md and anything it links to:
//
//	BLOG_DIR/2026-12-14-ski-trip/index.md   → /mf/2026-12-14-ski-trip/
//	BLOG_DIR/2026-12-14-ski-trip/lift.jpg   → /mf/2026-12-14-ski-trip/lift.jpg
//
// index.md starts with front matter. The title is optional: without one,
// the date is the post's heading.
//
//	---
//	title: Ski trip
//	date: 2026-12-14
//	---
var blogDir = os.Getenv("BLOG_DIR")

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

type post struct {
	Slug string
	// Title is optional; HasTitle is false when the date stands in for it.
	Title    string
	HasTitle bool
	Date     time.Time
	Body     template.HTML
}

type blogPage struct {
	Year  int
	Posts []post
	Post  post
}

func registerBlog(mux *http.ServeMux) {
	// The blog used to live at /blog/; keep old links working.
	mux.HandleFunc("GET /blog", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/mf/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /blog/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/mf/"+r.PathValue("rest"), http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /mf", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/mf/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /mf/{$}", blogOnly(serveBlogIndex))
	mux.HandleFunc("GET /mf/{slug}", blogOnly(func(w http.ResponseWriter, r *http.Request, root fs.FS) {
		http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
	}))
	mux.HandleFunc("GET /mf/{slug}/{$}", blogOnly(serveBlogPost))
	mux.HandleFunc("GET /mf/{slug}/{file...}", blogOnly(serveBlogFile))
}

// blogOnly 404s when the blog isn't configured or the path has a dotfile in
// it, marks every response noindex, and hands the handler the posts folder.
func blogOnly(h func(http.ResponseWriter, *http.Request, fs.FS)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if blogDir == "" {
			render(w, http.StatusNotFound, "404.html", nil)
			return
		}
		for _, part := range strings.Split(r.URL.Path, "/") {
			if strings.HasPrefix(part, ".") {
				render(w, http.StatusNotFound, "404.html", nil)
				return
			}
		}
		h(w, r, os.DirFS(blogDir))
	}
}

func serveBlogIndex(w http.ResponseWriter, r *http.Request, root fs.FS) {
	// A missing folder just means nothing has been deployed yet.
	entries, err := fs.ReadDir(root, ".")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("read blog dir", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	var posts []post
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p, err := loadPost(root, e.Name(), false)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				slog.Warn("skipping blog post", "slug", e.Name(), "err", err)
			}
			continue
		}
		posts = append(posts, p)
	}
	// Newest first; same-day posts by slug so the order is stable.
	slices.SortFunc(posts, func(a, b post) int {
		return cmp.Or(b.Date.Compare(a.Date), strings.Compare(a.Slug, b.Slug))
	})
	render(w, http.StatusOK, "blog-index.html", blogPage{Year: time.Now().Year(), Posts: posts})
}

func serveBlogPost(w http.ResponseWriter, r *http.Request, root fs.FS) {
	p, err := loadPost(root, r.PathValue("slug"), true)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("blog post", "slug", r.PathValue("slug"), "err", err)
		}
		render(w, http.StatusNotFound, "404.html", nil)
		return
	}
	render(w, http.StatusOK, "blog-post.html", blogPage{Year: time.Now().Year(), Post: p})
}

// serveBlogFile serves a post's photos and other files, but not its Markdown
// source or folder listings.
func serveBlogFile(w http.ResponseWriter, r *http.Request, root fs.FS) {
	name := path.Join(r.PathValue("slug"), r.PathValue("file"))
	info, err := fs.Stat(root, name)
	if err != nil || info.IsDir() || path.Ext(name) == ".md" {
		render(w, http.StatusNotFound, "404.html", nil)
		return
	}
	// ServeFileFS sends Last-Modified from the file, so browsers can revalidate.
	http.ServeFileFS(w, r, root, name)
}

// loadPost reads a post's front matter, and its body too when withBody is set
// (the index only needs titles and dates).
func loadPost(root fs.FS, slug string, withBody bool) (post, error) {
	src, err := fs.ReadFile(root, path.Join(slug, "index.md"))
	if err != nil {
		return post{}, err
	}
	meta, body, err := splitFrontMatter(src)
	if err != nil {
		return post{}, err
	}
	p := post{Slug: slug, Title: meta["title"], HasTitle: meta["title"] != ""}
	if p.Date, err = time.Parse(time.DateOnly, meta["date"]); err != nil {
		return post{}, fmt.Errorf("front matter date %q isn't YYYY-MM-DD", meta["date"])
	}
	if !p.HasTitle {
		p.Title = p.Date.Format("January 2, 2006")
	}
	if withBody {
		var buf bytes.Buffer
		// goldmark drops raw HTML unless told otherwise, so the output is safe
		// to mark as trusted.
		if err := markdown.Convert(body, &buf); err != nil {
			return post{}, err
		}
		p.Body = template.HTML(buf.String())
	}
	return p, nil
}

// splitFrontMatter parses the "key: value" lines between the leading pair of
// "---" lines and returns them along with the Markdown that follows.
func splitFrontMatter(src []byte) (map[string]string, []byte, error) {
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(src, []byte("---\n"))
	if !ok {
		return nil, nil, fmt.Errorf("index.md doesn't start with --- front matter")
	}
	head, body, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return nil, nil, fmt.Errorf("front matter has no closing ---")
	}
	meta := make(map[string]string)
	sc := bufio.NewScanner(bytes.NewReader(head))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, nil, fmt.Errorf("front matter line %q isn't key: value", line)
		}
		v = strings.TrimSpace(v)
		// Allow YAML-style quoting, e.g. title: "Skiing: day two".
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		meta[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return meta, body, nil
}
