package httpapi

import (
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

// removeStock takes out parts that were sold or scrapped. Clients from before
// it existed use adjustStock, which does not say what happened to the parts.
func (a *api) removeStock(w http.ResponseWriter, r *http.Request, u store.User) error {
	var in struct {
		LocationID int64  `json:"location_id"`
		Quantity   int32  `json:"quantity"`
		Outcome    string `json:"outcome"`
		PriceOre   *int64 `json:"price_ore"`
		Reason     string `json:"reason"`
	}
	return a.changeStock(w, r, &in, func(id int64) error {
		return a.store.RemoveStock(r.Context(), u.ID, id, in.LocationID, in.Quantity, in.Outcome, in.PriceOre, in.Reason)
	})
}

func (a *api) statistics(w http.ResponseWriter, r *http.Request, _ store.User) error {
	value, err := a.store.StockValue(r.Context())
	if err != nil {
		return err
	}
	months, err := a.store.SalesByMonth(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		Stock  store.StockValue     `json:"stock"`
		Months []store.MonthlySales `json:"months"`
	}{value, months})
}

func (a *api) listRemovals(w http.ResponseWriter, r *http.Request, _ store.User) error {
	limit, offset, err := page(r)
	if err != nil {
		return err
	}
	removals, err := a.store.Removals(r.Context(), limit, offset)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, removals)
}
