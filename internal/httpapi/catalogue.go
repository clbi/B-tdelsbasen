package httpapi

import (
	"net/http"
	"strconv"

	"github.com/clbi/B-tdelsbasen/internal/webapp"
)

// cataloguePath is where customers see the parts that are visible on the web.
// It is also in catalogue/vite.config.ts.
const cataloguePath = "/delar"

// addCatalogue serves the web catalogue to anyone. Everything it needs is under
// cataloguePath, so a proxy can pass on that path alone.
func (a *api) addCatalogue(mux *http.ServeMux) {
	app := webapp.Catalogue()
	local := http.NewServeMux()
	local.HandleFunc("GET /api/articles", a.withoutUser(a.searchCatalogue))
	local.HandleFunc("GET /api/articles/{id}", a.withoutUser(a.catalogueArticle))
	local.HandleFunc("GET /api/articles/{id}/image", a.withoutUser(a.catalogueImage))
	local.HandleFunc("POST /api/articles/{id}/inquiries", a.withoutUser(a.createInquiry))
	local.Handle("GET /", app)
	// Every article has an address of its own, which the app reads.
	local.HandleFunc("GET /{id}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := strconv.ParseInt(r.PathValue("id"), 10, 64); err == nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		app.ServeHTTP(w, r)
	})
	mux.Handle(cataloguePath+"/", http.StripPrefix(cataloguePath, http.NewCrossOriginProtection().Handler(local)))
	mux.Handle("GET /{$}", http.RedirectHandler(cataloguePath+"/", http.StatusFound))
}

func (a *api) searchCatalogue(w http.ResponseWriter, r *http.Request) error {
	limit, offset, err := page(r)
	if err != nil {
		return err
	}
	articles, err := a.store.SearchCatalogue(r.Context(), r.URL.Query().Get("q"), limit, offset)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, articles)
}

func (a *api) catalogueArticle(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	article, err := a.store.CatalogueArticle(r.Context(), id)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, article)
}

func (a *api) catalogueImage(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := a.store.CatalogueArticle(r.Context(), id); err != nil {
		return err
	}
	return a.writeImage(w, r, id)
}
