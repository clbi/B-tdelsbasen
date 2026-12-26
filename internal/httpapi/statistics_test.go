package httpapi_test

import (
	"reflect"
	"testing"
	"time"
)

func TestSalesAndStockValue(t *testing.T) {
	c := newClient(t)
	shelf := c.location("Hylla 1")
	var priced article
	in := m{"article_number": "A1", "name": "Impeller", "price_ore": 30000, "purchase_price_ore": 10000}
	c.do("POST", "/api/articles", in, 201, &priced)
	unpriced := c.article("A2", "Packning")
	c.article("A3", "Aldrig i lager")
	path, other := "/api/articles/"+itoa(priced.ID), "/api/articles/"+itoa(unpriced.ID)
	c.do("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": 10}, 200, nil)
	c.do("POST", other+"/stock/adjust", m{"location_id": shelf, "delta": 4}, 200, nil)

	remove := func(path string, quantity int, outcome string, price any) {
		t.Helper()
		c.do("POST", path+"/stock/remove", m{"location_id": shelf, "quantity": quantity, "outcome": outcome, "price_ore": price}, 200, nil)
	}
	remove(path, 2, "sold", nil)   // at the article's price
	remove(path, 1, "sold", 25000) // discount
	remove(path, 1, "scrapped", nil)
	remove(other, 1, "sold", nil)
	remove(other, 1, "scrapped", nil)
	// Neither says that anything was sold.
	c.do("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": -1}, 200, nil)
	c.do("POST", path+"/stock/count", m{"location_id": shelf, "quantity": 3}, 200, nil)

	for _, bad := range []m{
		{"quantity": 1}, {"quantity": 1, "outcome": "lost"}, {"quantity": 0, "outcome": "sold"}, {"quantity": -1, "outcome": "sold"},
		{"quantity": 1, "outcome": "sold", "price_ore": -1}, {"quantity": 1, "outcome": "scrapped", "price_ore": 1},
	} {
		bad["location_id"] = shelf
		c.fails("POST", path+"/stock/remove", bad, 422, "invalid")
	}
	c.fails("POST", path+"/stock/remove", m{"location_id": shelf, "quantity": 4, "outcome": "sold"}, 409, "insufficient_stock")

	// A new price changes the value of the stock, but not what was sold.
	in["price_ore"], in["purchase_price_ore"] = 40000, 20000
	c.do("PUT", path, in, 200, nil)

	var got struct {
		Stock  map[string]int64
		Months []m
	}
	c.do("GET", "/api/statistics", nil, 200, &got)
	if want := (map[string]int64{"quantity": 5, "price_ore": 120000, "purchase_price_ore": 60000, "without_price": 1, "without_purchase_price": 1}); !reflect.DeepEqual(got.Stock, want) {
		t.Errorf("stock: got %v, want %v", got.Stock, want)
	}
	if len(got.Months) != 1 {
		t.Fatalf("got %v", got.Months)
	}
	if _, err := time.Parse("2006-01", got.Months[0]["month"].(string)); err != nil {
		t.Error(err)
	}
	delete(got.Months[0], "month")
	if want := (m{"sold": 4., "sold_ore": 85000., "sold_without_price": 1., "scrapped": 2., "scrapped_ore": 10000., "scrapped_without_purchase_price": 1.}); !reflect.DeepEqual(got.Months[0], want) {
		t.Errorf("month: got %v, want %v", got.Months[0], want)
	}

	type removal struct {
		ArticleNumber string `json:"article_number"`
		Outcome       string
		Quantity      int
		PriceOre      *int64 `json:"price_ore"`
		UserName      string `json:"user_name"`
	}
	var removals []removal
	c.do("GET", "/api/removals?limit=2&offset=3", nil, 200, &removals)
	discounted, full := int64(25000), int64(30000)
	if want := []removal{{"A1", "sold", 1, &discounted, "Anna Ek"}, {"A1", "sold", 2, &full, "Anna Ek"}}; !reflect.DeepEqual(removals, want) {
		t.Errorf("removals: got %+v, want %+v", removals, want)
	}

	var history []removal
	c.do("GET", path+"/movements", nil, 200, &history)
	if last := history[len(history)-2]; last.Outcome != "sold" || last.PriceOre == nil || *last.PriceOre != full {
		t.Errorf("history: got %+v", last)
	}
}

func TestStatisticsOfEmptyRegister(t *testing.T) {
	c := newClient(t)
	var got struct {
		Stock  map[string]int64
		Months []m
	}
	c.do("GET", "/api/statistics", nil, 200, &got)
	if got.Stock["quantity"] != 0 || got.Months == nil || len(got.Months) != 0 {
		t.Fatalf("got %+v", got)
	}
}
