// Package webapp serves the two user interfaces that run in a browser: the
// browser version of the register, and the catalogue for customers.
package webapp

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist all:catalogue
var built embed.FS

// Handler serves the browser version of the register. Paths are relative to
// where it is served.
func Handler() http.Handler {
	return serve("dist", `The web app is not built. Run "npm run build:web" in client/frontend.`)
}

// Catalogue serves the web catalogue in the same way.
func Catalogue() http.Handler {
	return serve("catalogue", `The catalogue is not built. Run "npm run build" in catalogue.`)
}

func serve(dir, notBuilt string) http.Handler {
	files, err := fs.Sub(built, dir)
	if err != nil {
		panic(err) // only if the path above is misspelled
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		info, err := fs.Stat(files, name)
		if err != nil || info.IsDir() {
			if name == "index.html" {
				http.Error(w, notBuilt, http.StatusNotFound)
				return
			}
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self' data:; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(name, "assets/") {
			h.Set("Cache-Control", "public, max-age=31536000, immutable") // their names change with their contents
		} else {
			h.Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, files, name)
	})
}
