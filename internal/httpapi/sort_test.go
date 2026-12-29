package httpapi_test

import (
	"slices"
	"strings"
	"testing"
)

func TestSortArticles(t *testing.T) {
	c := newClient(t)
	shelf := c.location("A1")
	for _, a := range []struct {
		number, name, brand string
		price               any
		web                 bool
		quantity            int
	}{
		{"D1", "Ärta", "yamaha", 500, false, 2},
		{"D2", "ankare", "", nil, false, 10},
		{"D3", "Zink", "Volvo", 9000, true, 0},
		{"D4", "Åra", "Yamaha", 500, true, 1},
	} {
		var made struct{ ID int64 }
		c.do("POST", "/api/articles", m{"article_number": a.number, "name": a.name, "brand": a.brand, "price_ore": a.price, "visible_on_web": a.web}, 201, &made)
		if a.quantity > 0 {
			c.do("POST", "/api/articles/"+itoa(made.ID)+"/stock/adjust", m{"location_id": shelf, "delta": a.quantity}, 200, nil)
		}
	}
	for sort, want := range map[string]string{
		"":          "D1 D2 D3 D4",
		"-number":   "D4 D3 D2 D1",
		"name":      "D2 D3 D4 D1", // Swedish: å and ä after z
		"-name":     "D1 D4 D3 D2",
		"brand":     "D3 D1 D4 D2", // without a brand last, both ways
		"-brand":    "D4 D1 D3 D2",
		"quantity":  "D3 D4 D1 D2",
		"-quantity": "D2 D1 D4 D3",
		"price":     "D1 D4 D3 D2", // the same price in number order
		"-price":    "D3 D1 D4 D2",
		"web":       "D3 D4 D1 D2",
		"-web":      "D1 D2 D3 D4",
	} {
		if got := strings.Join(c.found("/api/articles?sort="+sort), " "); got != want {
			t.Errorf("sort %q: got %s, want %s", sort, got, want)
		}
	}
	// The order holds across pages and in a search.
	if got := c.found("/api/articles?sort=-price&limit=2&offset=1"); !slices.Equal(got, []string{"D1", "D4"}) {
		t.Errorf("second page: got %v", got)
	}
	if got := c.found("/api/articles?q=yamaha&sort=-number"); !slices.Equal(got, []string{"D4", "D1"}) {
		t.Errorf("search: got %v", got)
	}
	c.do("GET", "/api/deleted-articles?sort=name", nil, 200, nil)
	c.fails("GET", "/api/articles?sort=price%20desc", nil, 422, "invalid")
	c.fails("GET", "/api/articles?sort=id", nil, 422, "invalid")
}
