package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/clbi/B-tdelsbasen/internal/webapp"
)

// catalogueAPI answers the catalogue's own requests. It is also in catalogue/src/api.ts.
const catalogueAPI = "/delar/api"

// addCatalogue serves the web catalogue to anyone, at the root of the address.
func (a *api) addCatalogue(mux *http.ServeMux) {
	open := http.NewServeMux()
	open.HandleFunc("GET /articles", a.withoutUser(a.searchCatalogue))
	open.HandleFunc("GET /articles/{id}", a.withoutUser(a.catalogueArticle))
	open.HandleFunc("GET /articles/{id}/image", a.withoutUser(a.catalogueImage))
	open.HandleFunc("POST /articles/{id}/inquiries", a.withoutUser(a.createInquiry))
	mux.Handle(catalogueAPI+"/", http.StripPrefix(catalogueAPI, http.NewCrossOriginProtection().Handler(open)))

	app := webapp.Catalogue()
	mux.Handle("/", app)
	// Every article has an address of its own, which the app reads.
	mux.HandleFunc("GET /{id}", func(w http.ResponseWriter, r *http.Request) {
		if isID(r.PathValue("id")) {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		app.ServeHTTP(w, r)
	})

	// Where the catalogue was at first.
	toRoot := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, (&url.URL{Path: "/", RawQuery: r.URL.RawQuery}).String(), http.StatusMovedPermanently)
	}
	mux.HandleFunc("GET /delar", toRoot)
	mux.HandleFunc("GET /delar/{$}", toRoot)
	mux.HandleFunc("GET /delar/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !isID(r.PathValue("id")) {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/"+r.PathValue("id"), http.StatusMovedPermanently)
	})
}

func isID(s string) bool {
	_, err := strconv.ParseUint(s, 10, 63)
	return err == nil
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
