package httpapi_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

// locations returns the codes in use and how many parts are at each.
func (c *client) locations() map[string]int {
	c.t.Helper()
	var all []struct {
		Code     string
		Quantity int
	}
	c.do("GET", "/api/locations", nil, 200, &all)
	found := map[string]int{}
	for _, l := range all {
		found[l.Code] = l.Quantity
	}
	return found
}

func (c *client) wantLocations(want map[string]int) {
	c.t.Helper()
	got := c.locations()
	same := len(got) == len(want)
	for code, quantity := range want {
		q, found := got[code]
		same = same && found && q == quantity
	}
	if !same {
		c.t.Errorf("locations: got %v, want %v", got, want)
	}
}

func TestDeleteLocation(t *testing.T) {
	c := newClient(t)
	shelf, box := c.location("A1"), c.location("B2")
	a := c.article("IMP-1", "Impeller")
	path, remove := "/api/articles/"+itoa(a.ID), "/api/locations/"+itoa(shelf)+"/delete"
	c.add(a.ID, shelf, 5)
	c.wantLocations(map[string]int{"A1": 5, "B2": 0})
	c.fails("POST", remove, nil, 409, "location_not_empty")
	c.wantLocations(map[string]int{"A1": 5, "B2": 0})

	c.do("POST", path+"/stock/move", m{"from_location_id": shelf, "to_location_id": box, "quantity": 5}, 200, nil)
	c.do("POST", remove, nil, 204, nil)
	c.do("POST", remove, nil, 204, nil) // a colleague was faster
	c.wantLocations(map[string]int{"B2": 5})
	c.fails("POST", "/api/locations/999/delete", nil, 404, "not_found")

	// Nothing can be put there, but the history still says where the parts were.
	c.fails("PUT", "/api/locations/"+itoa(shelf), m{"code": "A1"}, 404, "not_found")
	c.fails("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": 1}, 404, "not_found")
	c.fails("POST", path+"/stock/count", m{"location_id": shelf, "quantity": 1}, 404, "not_found")
	c.fails("POST", path+"/stock/move", m{"from_location_id": box, "to_location_id": shelf, "quantity": 1}, 404, "not_found")
	var history []struct {
		LocationCode string `json:"location_code"`
	}
	c.do("GET", path+"/movements", nil, 200, &history)
	if len(history) != 3 || history[2].LocationCode != "A1" {
		t.Errorf("history: got %v", history)
	}

	// The same code again is the same place.
	if again := c.location("A1"); again != shelf {
		t.Errorf("got location %d, want %d", again, shelf)
	}
	c.fails("POST", "/api/locations", m{"code": "A1"}, 409, "duplicate")
	c.add(a.ID, shelf, 1)
}

func TestLocationOfDeletedArticle(t *testing.T) {
	c := newClient(t)
	shelf, box := c.location("A1"), c.location("B2")
	a := c.article("IMP-1", "Impeller")
	path := "/api/articles/" + itoa(a.ID)
	c.add(a.ID, shelf, 5)
	c.do("POST", path+"/delete", nil, 200, nil)
	c.wantLocations(map[string]int{"A1": 0, "B2": 0})
	c.do("POST", "/api/locations/"+itoa(shelf)+"/delete", nil, 204, nil)

	// While another place has the code, the article has nowhere to go back to.
	c.do("PUT", "/api/locations/"+itoa(box), m{"code": "A1"}, 200, nil)
	c.fails("POST", path+"/restore", nil, 409, "location_taken")
	if got := c.found("/api/deleted-articles"); len(got) != 1 {
		t.Errorf("deleted: got %v", got)
	}
	c.do("PUT", "/api/locations/"+itoa(box), m{"code": "B2"}, 200, nil)
	c.do("POST", path+"/restore", nil, 200, nil)
	c.wantLocations(map[string]int{"A1": 5, "B2": 0})
}

func TestImportToDeletedLocation(t *testing.T) {
	c := newClient(t)
	shelf := c.location("A1")
	c.do("POST", "/api/locations/"+itoa(shelf)+"/delete", nil, 204, nil)
	articles := []store.ImportArticle{{ArticleNumber: "IMP-1", Stock: []store.ImportStock{{LocationCode: "A1", Quantity: 2}}}}
	plan, err := c.store.PlanImport(t.Context(), articles)
	if err != nil || strings.Join(plan.NewLocations, " ") != "A1" {
		t.Fatalf("got %v, %v", plan.NewLocations, err)
	}
	if _, err := c.store.Import(t.Context(), 1, articles, false, plan.Fingerprint); err != nil {
		t.Fatal(err)
	}
	c.wantLocations(map[string]int{"A1": 2})
	if again := c.location("A2"); again == shelf {
		t.Error("another code got the same location")
	}
}

// Parts must never end up at a location that is being deleted.
func TestDeleteLocationWhileStockIsAdded(t *testing.T) {
	c := newClient(t)
	a := c.article("IMP-1", "Impeller")
	for range 20 {
		shelf := c.location("A1")
		var wg sync.WaitGroup
		var added, deleted error
		wg.Go(func() { added = c.store.AdjustStock(t.Context(), 1, a.ID, shelf, 1, "") })
		wg.Go(func() { deleted = c.store.DeleteLocation(t.Context(), shelf) })
		wg.Wait()
		switch {
		case added == nil && errors.Is(deleted, store.ErrLocationNotEmpty):
			if err := c.store.AdjustStock(t.Context(), 1, a.ID, shelf, -1, ""); err != nil {
				t.Fatal(err)
			}
			if err := c.store.DeleteLocation(t.Context(), shelf); err != nil {
				t.Fatal(err)
			}
		case errors.Is(added, store.ErrNotFound) && deleted == nil:
		default:
			t.Fatalf("added: %v, deleted: %v", added, deleted)
		}
	}
}
