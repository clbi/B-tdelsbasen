package httpapi

import (
	"context"
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type articleWithStock struct {
	store.Article
	Stock  []store.StockLevel `json:"stock"`
	Parts  []store.Part       `json:"parts"` // what it is made of, if it is a kit
	PartOf []store.KitRef     `json:"part_of"`
}

func (a *api) searchArticles(w http.ResponseWriter, r *http.Request, _ store.User) error {
	return writeFound(w, r, a.store.SearchArticles)
}

func (a *api) searchDeletedArticles(w http.ResponseWriter, r *http.Request, _ store.User) error {
	return writeFound(w, r, a.store.SearchDeletedArticles)
}

func writeFound(w http.ResponseWriter, r *http.Request, search func(ctx context.Context, query, sort string, limit, offset int) ([]store.Article, error)) error {
	limit, offset, err := page(r)
	if err != nil {
		return err
	}
	articles, err := search(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("sort"), limit, offset)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, articles)
}

func (a *api) createArticle(w http.ResponseWriter, r *http.Request, _ store.User) error {
	var in store.ArticleInput
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	article, err := a.store.CreateArticle(r.Context(), in)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, articleWithStock{article, []store.StockLevel{}, []store.Part{}, []store.KitRef{}})
}

func (a *api) updateArticle(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in store.ArticleInput
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if _, err := a.store.UpdateArticle(r.Context(), id, in); err != nil {
		return err
	}
	return a.writeArticle(w, r, id)
}

func (a *api) deleteArticle(w http.ResponseWriter, r *http.Request, _ store.User) error {
	return a.setDeleted(w, r, a.store.DeleteArticle)
}

func (a *api) restoreArticle(w http.ResponseWriter, r *http.Request, _ store.User) error {
	return a.setDeleted(w, r, a.store.RestoreArticle)
}

func (a *api) setDeleted(w http.ResponseWriter, r *http.Request, change func(ctx context.Context, id int64) error) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := change(r.Context(), id); err != nil {
		return err
	}
	return a.writeArticle(w, r, id)
}

func (a *api) getArticle(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	return a.writeArticle(w, r, id)
}

func (a *api) writeArticle(w http.ResponseWriter, r *http.Request, id int64) error {
	article, err := a.store.Article(r.Context(), id)
	if err != nil {
		return err
	}
	stock, err := a.store.Stock(r.Context(), id)
	if err != nil {
		return err
	}
	parts, err := a.store.Parts(r.Context(), id)
	if err != nil {
		return err
	}
	partOf, err := a.store.PartOf(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, articleWithStock{article, stock, parts, partOf})
}

func (a *api) movements(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	limit, offset, err := page(r)
	if err != nil {
		return err
	}
	if _, err := a.store.Article(r.Context(), id); err != nil {
		return err
	}
	movements, err := a.store.Movements(r.Context(), id, limit, offset)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, movements)
}

func (a *api) adjustStock(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		LocationID int64  `json:"location_id"`
		Delta      int32  `json:"delta"`
		Reason     string `json:"reason"`
	}
	return a.changeStock(w, r, &in, func(id int64) error {
		return a.store.AdjustStock(r.Context(), u.ID, id, in.LocationID, in.Delta, in.Reason)
	})
}

func (a *api) countStock(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		LocationID int64 `json:"location_id"`
		// A pointer, so that a forgotten quantity isn't taken as a count of zero.
		Quantity *int32 `json:"quantity"`
		Reason   string `json:"reason"`
	}
	return a.changeStock(w, r, &in, func(id int64) error {
		if in.Quantity == nil {
			return badRequest{"quantity is required"}
		}
		return a.store.CountStock(r.Context(), u.ID, id, in.LocationID, *in.Quantity, in.Reason)
	})
}

func (a *api) moveStock(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		FromLocationID int64  `json:"from_location_id"`
		ToLocationID   int64  `json:"to_location_id"`
		Quantity       int32  `json:"quantity"`
		Reason         string `json:"reason"`
	}
	return a.changeStock(w, r, &in, func(id int64) error {
		return a.store.MoveStock(r.Context(), u.ID, id, in.FromLocationID, in.ToLocationID, in.Quantity, in.Reason)
	})
}

// changeStock reads the body into in, runs change and answers with the article's new stock.
func (a *api) changeStock(w http.ResponseWriter, r *http.Request, in any, change func(articleID int64) error) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := readJSON(w, r, in); err != nil {
		return err
	}
	if err := change(id); err != nil {
		return err
	}
	return a.writeArticle(w, r, id)
}

func (a *api) setParts(w http.ResponseWriter, r *http.Request, _ store.User) error {
	var in struct {
		Parts *[]store.PartInput `json:"parts"`
	}
	return a.changeStock(w, r, &in, func(id int64) error {
		if in.Parts == nil {
			return badRequest{"parts is required"}
		}
		return a.store.SetParts(r.Context(), id, *in.Parts)
	})
}

func (a *api) sellKit(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		Quantity int32        `json:"quantity"`
		PriceOre *int64       `json:"price_ore"` // for one kit
		Reason   string       `json:"reason"`
		Picks    []store.Pick `json:"picks"`
	}
	return a.changeStock(w, r, &in, func(id int64) error {
		return a.store.SellKit(r.Context(), u.ID, id, in.Quantity, in.PriceOre, in.Reason, in.Picks)
	})
}

func (a *api) listLocations(w http.ResponseWriter, r *http.Request, _ store.User) error {
	locations, err := a.store.Locations(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, locations)
}

func (a *api) createLocation(w http.ResponseWriter, r *http.Request, _ store.User) error {
	var in store.LocationInput
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	location, err := a.store.CreateLocation(r.Context(), in)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, location)
}

func (a *api) updateLocation(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in store.LocationInput
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	location, err := a.store.UpdateLocation(r.Context(), id, in)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, location)
}

func (a *api) deleteLocation(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteLocation(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
