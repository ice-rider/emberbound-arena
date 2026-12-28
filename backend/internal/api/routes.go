package api

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// Routes composes the existing readiness/liveness mux with the trial endpoint.
// A trusted, separately built frontend may be provided for same-origin QA.
// Never fall through to index.html for missing API routes or list directories.
func Routes(health, simulate, profiles http.Handler, dist fs.FS, extensions ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/healthz", health)
	mux.Handle("/readyz", health)
	mux.Handle(Path, simulate)
	if profiles != nil {
		for _, route := range []string{guestPath, profilePath, inventoryPath, walletPath} {
			mux.Handle(route, profiles)
		}
	}
	for _, register := range extensions {
		register(mux)
	}
	mux.Handle("/api/", http.NotFoundHandler())
	if dist != nil {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			name := strings.TrimPrefix(r.URL.Path, "/")
			if name == "" {
				name = "index.html"
			}
			if !fs.ValidPath(name) {
				http.NotFound(w, r)
				return
			}
			for _, part := range strings.Split(name, "/") {
				if strings.HasPrefix(part, ".") {
					http.NotFound(w, r)
					return
				}
			}
			f, err := dist.Open(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer func() { _ = f.Close() }()
			fi, err := f.Stat()
			if err != nil || !fi.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if mt := mime.TypeByExtension(path.Ext(name)); mt != "" {
				w.Header().Set("Content-Type", mt)
			}
			if r.Method != http.MethodHead {
				_, _ = io.Copy(w, f)
			}
		})
	}
	return mux
}
