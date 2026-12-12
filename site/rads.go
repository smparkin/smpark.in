package site

import (
	"crypto/sha256"
	"crypto/subtle"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// The RADS area is a private gallery behind HTTP Basic Auth. Its files are not
// in this repo or the image: they're read at request time from RADS_DIR, a
// read-only mount on the host that the scratch repo deploys into. The password
// comes from RADS_PASSWORD (in an env file on the host). Without both, the area
// doesn't exist and every path under it is a 404.
var (
	radsPass  = os.Getenv("RADS_PASSWORD")
	radsDir   = os.Getenv("RADS_DIR")
	radsRealm = `Basic realm="RADS", charset="UTF-8"`
)

func registerRADS(mux *http.ServeMux) {
	mux.HandleFunc("GET /rads", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/rads/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /rads/", serveRADS)
}

func serveRADS(w http.ResponseWriter, r *http.Request) {
	if radsPass == "" || radsDir == "" {
		render(w, http.StatusNotFound, "404.html", nil)
		return
	}
	// Any username; only the password is checked. Comparing hashes keeps the
	// comparison constant-time regardless of length.
	_, pass, ok := r.BasicAuth()
	got, want := sha256.Sum256([]byte(pass)), sha256.Sum256([]byte(radsPass))
	if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		w.Header().Set("WWW-Authenticate", radsRealm)
		http.Error(w, "password required", http.StatusUnauthorized)
		return
	}

	// Nothing here should be cached by Cloudflare or indexed.
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")

	root := os.DirFS(radsDir)
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/rads")
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		name = "."
	}
	// No dotfiles, and folders only through their index.html (no listings).
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") && part != "." {
			render(w, http.StatusNotFound, "404.html", nil)
			return
		}
	}
	info, err := fs.Stat(root, name)
	if err == nil && info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}
		name = path.Join(name, "index.html")
		info, err = fs.Stat(root, name)
	}
	if err != nil || info.IsDir() {
		render(w, http.StatusNotFound, "404.html", nil)
		return
	}
	// ServeFileFS sends Last-Modified from the file, so browsers can revalidate.
	// It redirects .../index.html to .../, which is what we want.
	http.ServeFileFS(w, r, root, name)
}
