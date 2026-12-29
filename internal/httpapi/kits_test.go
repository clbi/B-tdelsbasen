package httpapi_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type kit struct {
	article
	IsKit            bool   `json:"is_kit"`
	PurchasePriceOre *int64 `json:"purchase_price_ore"`
	Parts            []struct {
		ArticleID int64 `json:"article_id"`
		Quantity  int
		Stock     []struct{ Quantity int }
	}
	PartOf []struct {
		ArticleNumber string `json:"article_number"`
	} `json:"part_of"`
}

func (c *client) get(id int64) kit {
	c.t.Helper()
	var k kit
	c.do("GET", "/api/articles/"+itoa(id), nil, 200, &k)
	return k
}

func (c *client) priced(number string, price, purchase int) int64 {
	c.t.Helper()
	var a article
	c.do("POST", "/api/articles", m{"article_number": number, "name": number, "price_ore": price, "purchase_price_ore": purchase, "visible_on_web": true}, 201, &a)
	return a.ID
}

func (c *client) add(id, location int64, quantity int) {
	c.t.Helper()
	c.do("POST", "/api/articles/"+itoa(id)+"/stock/adjust", m{"location_id": location, "delta": quantity}, 200, nil)
}

func pick(article, location int64, quantity int) m {
	return m{"article_id": article, "location_id": location, "quantity": quantity}
}

func part(article int64, quantity int) m { return m{"article_id": article, "quantity": quantity} }

func TestKit(t *testing.T) {
	c := newClient(t)
	shelf, van := c.location("A1"), c.location("BUSS")
	filter, plug := c.priced("FILTER", 10000, 4000), c.priced("STIFT", 5000, 1000)
	id := c.priced("SATS", 20000, 1)
	path, public := "/api/articles/"+itoa(id), "/delar/api/articles/"+itoa(id)
	c.add(filter, shelf, 3)
	c.add(plug, shelf, 5)
	c.add(plug, van, 4)

	inStock := func() (is bool) {
		var a struct {
			InStock bool `json:"in_stock"`
		}
		c.do("GET", public, nil, 200, &a)
		return a.InStock
	}
	if inStock() {
		t.Error("in stock before it has parts")
	}
	var k kit
	c.do("PUT", path+"/parts", m{"parts": []m{part(filter, 1), part(plug, 4)}}, 200, &k)
	if !k.IsKit || k.TotalQuantity != 2 || len(k.Parts) != 2 || len(k.Parts[1].Stock) != 2 || *k.PurchasePriceOre != 8000 {
		t.Fatalf("got %+v", k)
	}
	if got := c.get(plug); got.IsKit || len(got.PartOf) != 1 || got.PartOf[0].ArticleNumber != "SATS" {
		t.Errorf("part: got %+v", got)
	}
	if !inStock() {
		t.Error("not in stock on the web")
	}
	if !strings.Contains(c.exported(), "1 st FILTER, 4 st STIFT") {
		t.Error("the export does not say what the kit is made of")
	}

	// A change from a client that knows nothing of kits leaves the parts alone.
	c.do("PUT", path, m{"article_number": "SATS", "name": "Servicesats", "price_ore": 20000, "visible_on_web": true}, 200, &k)
	if len(k.Parts) != 2 {
		t.Errorf("the parts are gone: %+v", k)
	}

	// Refused sales change nothing.
	sell := path + "/stock/sell-kit"
	c.fails("POST", sell, m{"quantity": 1, "picks": []m{pick(filter, shelf, 1), pick(plug, shelf, 3)}}, 409, "wrong_picks")
	c.fails("POST", sell, m{"quantity": 1, "picks": []m{pick(filter, shelf, 1), pick(plug, shelf, 5), pick(plug, van, -1)}}, 422, "invalid")
	c.fails("POST", sell, m{"quantity": 1, "picks": []m{pick(filter, shelf, 1), pick(plug, shelf, 4), pick(id, shelf, 1)}}, 409, "wrong_picks")
	c.fails("POST", sell, m{"quantity": 2, "picks": []m{pick(filter, shelf, 2), pick(plug, shelf, 8)}}, 409, "insufficient_stock")
	c.fails("POST", sell, m{"quantity": 0}, 422, "invalid")
	if got := c.get(id); got.TotalQuantity != 2 {
		t.Fatalf("a refused sale altered the stock: %+v", got)
	}

	c.do("POST", sell, m{"quantity": 2, "price_ore": 18000, "reason": "Vårservice",
		"picks": []m{pick(filter, shelf, 2), pick(plug, shelf, 5), pick(plug, van, 3)}}, 200, &k)
	if k.TotalQuantity != 0 || c.get(filter).TotalQuantity != 1 || c.get(plug).TotalQuantity != 1 {
		t.Errorf("after the sale: %+v", k)
	}
	if inStock() {
		t.Error("still in stock on the web")
	}

	// The money is counted once, for the kit.
	var statistics struct{ Months []map[string]any }
	c.do("GET", "/api/statistics", nil, 200, &statistics)
	if s := statistics.Months; len(s) != 1 || s[0]["sold"] != 2. || s[0]["sold_ore"] != 36000. || s[0]["sold_without_price"] != 0. {
		t.Errorf("statistics: got %+v", s)
	}
	var removals []struct {
		ArticleNumber    string `json:"article_number"`
		PurchasePriceOre int    `json:"purchase_price_ore"`
	}
	c.do("GET", "/api/removals", nil, 200, &removals)
	if len(removals) != 1 || removals[0].ArticleNumber != "SATS" || removals[0].PurchasePriceOre != 8000 {
		t.Errorf("removals: got %+v", removals)
	}
	type movement struct {
		Delta        int
		LocationCode string  `json:"location_code"`
		KitNumber    *string `json:"kit_number"`
		Reason       string
	}
	var history []movement
	c.do("GET", path+"/movements", nil, 200, &history)
	if len(history) != 1 || !reflect.DeepEqual(history[0], movement{Delta: -2, Reason: "Vårservice"}) {
		t.Errorf("the kit's history: got %+v", history)
	}
	c.do("GET", "/api/articles/"+itoa(plug)+"/movements", nil, 200, &history)
	if len(history) != 4 || history[0].Delta != -3 || history[0].KitNumber == nil || *history[0].KitNumber != "SATS" {
		t.Errorf("the part's history: got %+v", history)
	}

	// Without a price of its own, the sale gets the kit's.
	c.add(plug, van, 3)
	c.do("POST", sell, m{"quantity": 1, "picks": []m{pick(filter, shelf, 1), pick(plug, van, 4)}}, 200, nil)
	c.do("GET", "/api/statistics", nil, 200, &statistics)
	if got := statistics.Months[0]["sold_ore"]; got != 56000. {
		t.Errorf("sold for %v", got)
	}
}

func TestKitRules(t *testing.T) {
	c := newClient(t)
	shelf := c.location("A1")
	a, b, id, other := c.article("A", "A").ID, c.article("B", "B").ID, c.article("SATS", "Sats").ID, c.article("SATS-2", "Sats").ID
	path := func(id int64) string { return "/api/articles/" + itoa(id) }
	parts := func(p ...m) m { return m{"parts": append([]m{}, p...)} }
	c.do("PUT", path(id)+"/parts", parts(part(a, 1), part(b, 1)), 200, nil)

	// A kit has no stock of its own.
	c.fails("POST", path(id)+"/stock/adjust", m{"location_id": shelf, "delta": 1}, 409, "is_kit")
	c.fails("POST", path(id)+"/stock/count", m{"location_id": shelf, "quantity": 0}, 409, "is_kit")
	c.fails("POST", path(id)+"/stock/remove", m{"location_id": shelf, "quantity": 1, "outcome": "sold"}, 409, "is_kit")
	c.add(other, shelf, 1)
	c.fails("PUT", path(other)+"/parts", parts(part(a, 1)), 409, "has_stock")
	c.do("POST", path(other)+"/stock/count", m{"location_id": shelf, "quantity": 0}, 200, nil)

	// A kit is not part of another.
	c.fails("PUT", path(other)+"/parts", parts(part(id, 1)), 409, "nested_kit")
	c.fails("PUT", path(a)+"/parts", parts(part(other, 1)), 409, "nested_kit")
	c.fails("PUT", path(other)+"/parts", parts(part(other, 1)), 422, "invalid")
	c.fails("PUT", path(other)+"/parts", parts(part(a, 0)), 422, "invalid")
	c.fails("PUT", path(other)+"/parts", parts(part(a, 1), part(a, 2)), 409, "duplicate")
	c.fails("PUT", path(other)+"/parts", parts(part(999, 1)), 404, "not_found")
	c.fails("PUT", path(other)+"/parts", m{}, 400, "bad_request")
	c.fails("PUT", "/api/articles/999/parts", parts(part(a, 1)), 404, "not_found")
	c.fails("POST", path(other)+"/stock/sell-kit", m{"quantity": 1, "picks": []m{}}, 409, "wrong_picks")
	if c.get(other).IsKit {
		t.Error("a refused change made it a kit")
	}

	// A part that a kit needs stays.
	c.add(a, shelf, 1)
	c.add(b, shelf, 1)
	c.fails("POST", path(a)+"/delete", nil, 409, "in_kit")
	c.do("POST", path(id)+"/delete", nil, 200, nil)
	c.do("POST", path(a)+"/delete", nil, 200, nil)
	c.do("POST", path(id)+"/restore", nil, 200, nil)
	if k := c.get(id); k.TotalQuantity != 0 || len(k.Parts) != 2 || len(k.Parts[0].Stock) != 0 {
		t.Errorf("with a deleted part: got %+v", k)
	}
	c.fails("POST", path(id)+"/stock/sell-kit", m{"quantity": 1, "picks": []m{pick(a, shelf, 1), pick(b, shelf, 1)}}, 404, "not_found")
	c.do("PUT", path(id)+"/parts", parts(part(b, 1)), 200, nil)
	c.do("PUT", path(id)+"/parts", parts(), 200, nil)
	if k := c.get(id); k.IsKit || k.TotalQuantity != 0 {
		t.Errorf("without parts: got %+v", k)
	}
	c.add(id, shelf, 1)
}

// Kits that share parts in different order must neither sell the same part twice nor block each other.
func TestKitsShareParts(t *testing.T) {
	c := newClient(t)
	ctx := context.Background()
	shelf := c.location("A1")
	a, b := c.article("A", "A").ID, c.article("B", "B").ID
	kits := []int64{c.article("K1", "K").ID, c.article("K2", "K").ID}
	for _, id := range kits {
		c.do("PUT", "/api/articles/"+itoa(id)+"/parts", m{"parts": []m{part(a, 1), part(b, 1)}}, 200, nil)
	}
	c.add(a, shelf, 3)
	c.add(b, shelf, 5)
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := range errs {
		picks := []store.Pick{{ArticleID: a, LocationID: shelf, Quantity: 1}, {ArticleID: b, LocationID: shelf, Quantity: 1}}
		if i%2 == 1 {
			picks[0], picks[1] = picks[1], picks[0]
		}
		wg.Go(func() { errs[i] = c.store.SellKit(ctx, 1, kits[i%2], 1, nil, "", picks) })
	}
	wg.Wait()
	sold := 0
	for _, err := range errs {
		if err == nil {
			sold++
		} else if !errors.Is(err, store.ErrInsufficientStock) {
			t.Errorf("got %v", err)
		}
	}
	if sold != 3 || c.get(a).TotalQuantity != 0 || c.get(b).TotalQuantity != 2 {
		t.Errorf("sold %d", sold)
	}
}
