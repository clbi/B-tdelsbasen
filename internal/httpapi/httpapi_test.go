package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/clbi/B-tdelsbasen/internal/auth"
	"github.com/clbi/B-tdelsbasen/internal/httpapi"
	"github.com/clbi/B-tdelsbasen/internal/mail"
	"github.com/clbi/B-tdelsbasen/internal/store"
	"github.com/jackc/pgx/v5"
)

type client struct {
	t     *testing.T
	url   string
	token string
	store *store.Store
	db    *pgx.Conn
	// The device that anna's passkey is on.
	device *device
	mailer *mail.Mailer
}

// newClient serves the API on an empty schema of its own, logged in as "anna".
func newClient(t *testing.T) *client {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(ctx) })
	schema := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Exec(ctx, "drop schema "+schema+" cascade") })

	if _, err := admin.Exec(ctx, "set search_path to "+schema); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	s, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	au, err := auth.New(s, publicURL)
	if err != nil {
		t.Fatal(err)
	}
	anna, err := s.CreateUser(ctx, "Anna", "Anna Ek")
	if err != nil {
		t.Fatal(err)
	}
	link, err := au.Invite(ctx, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	mailer := &mail.Mailer{Store: s, Addrs: []string{"127.0.0.1:1"}} // nothing listens there
	srv := httptest.NewServer(httpapi.New(s, au, mailer))
	t.Cleanup(srv.Close)

	c := &client{t: t, url: srv.URL, store: s, db: admin, mailer: mailer}
	c.device = c.register(link)
	c.token = c.login(c.device)
	return c
}

type m = map[string]any

func (c *client) do(method, path string, body any, wantStatus int, out any) {
	c.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		c.t.Fatal(err)
	}
	req, err := http.NewRequest(method, c.url+path, bytes.NewReader(b))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var raw json.RawMessage
	json.NewDecoder(res.Body).Decode(&raw)
	if res.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: got %d %s, want %d", method, path, res.StatusCode, raw, wantStatus)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *client) download(path string) []byte {
	c.t.Helper()
	req, err := http.NewRequest("GET", c.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 {
		c.t.Fatalf("GET %s: got %s, %v", path, res.Status, err)
	}
	return b
}

func (c *client) fails(method, path string, body any, wantStatus int, wantCode string) {
	c.t.Helper()
	var e struct{ Code string }
	c.do(method, path, body, wantStatus, &e)
	if e.Code != wantCode {
		c.t.Fatalf("%s %s: got code %q, want %q", method, path, e.Code, wantCode)
	}
}

type article struct {
	ID            int64
	Name          string
	VisibleOnWeb  bool  `json:"visible_on_web"`
	PriceOre      *int  `json:"price_ore"`
	TotalQuantity int64 `json:"total_quantity"`
	Stock         []struct {
		LocationCode string `json:"location_code"`
		Quantity     int
	}
}

func (c *client) article(number, name string) article {
	c.t.Helper()
	var a article
	c.do("POST", "/api/articles", m{"article_number": number, "name": name}, 201, &a)
	return a
}

func (c *client) location(code string) (id int64) {
	c.t.Helper()
	var l struct{ ID int64 }
	c.do("POST", "/api/locations", m{"code": code}, 201, &l)
	return l.ID
}

func TestRegisterRequiresLogin(t *testing.T) {
	c := newClient(t)
	c.token = ""
	for _, r := range [][2]string{
		{"GET", "/api/articles"}, {"POST", "/api/articles"}, {"GET", "/api/articles/1"}, {"PUT", "/api/articles/1"},
		{"GET", "/api/articles/1/movements"}, {"POST", "/api/articles/1/stock/adjust"},
		{"POST", "/api/articles/1/stock/count"}, {"POST", "/api/articles/1/stock/move"}, {"POST", "/api/articles/1/stock/remove"},
		{"PUT", "/api/articles/1/parts"}, {"POST", "/api/articles/1/stock/sell-kit"},
		{"GET", "/api/statistics"}, {"GET", "/api/removals"}, {"POST", "/api/import/preview"}, {"POST", "/api/import"},
		{"GET", "/api/users"}, {"POST", "/api/users"}, {"POST", "/api/users/1/invite"}, {"POST", "/api/users/1/reset"},
		{"GET", "/api/articles/1/image"}, {"PUT", "/api/articles/1/image"}, {"POST", "/api/articles/1/image/delete"},
		{"GET", "/api/inquiries"}, {"GET", "/api/inquiries/count"}, {"PUT", "/api/inquiries/1"}, {"POST", "/api/inquiries/1/delete"},
		{"GET", "/api/locations"}, {"POST", "/api/locations"}, {"PUT", "/api/locations/1"}, {"POST", "/api/locations/1/delete"},
	} {
		c.fails(r[0], r[1], nil, 401, "not_logged_in")
	}
}

func TestArticleNeedsPriceToBeVisible(t *testing.T) {
	c := newClient(t)
	in := m{"article_number": "IMP-1", "name": "Impeller", "visible_on_web": true}
	c.fails("POST", "/api/articles", in, 422, "price_required")
	in["price_ore"] = 34900
	var a article
	c.do("POST", "/api/articles", in, 201, &a)
	if !a.VisibleOnWeb || a.PriceOre == nil || *a.PriceOre != 34900 {
		t.Fatalf("got %+v", a)
	}
	in["price_ore"] = nil
	c.fails("PUT", "/api/articles/"+itoa(a.ID), in, 422, "price_required")
	in["price_ore"] = -1
	c.fails("PUT", "/api/articles/"+itoa(a.ID), in, 422, "invalid")
}

func TestArticleNumberIsUniqueAndRequired(t *testing.T) {
	c := newClient(t)
	c.article("A1", "Propeller")
	c.fails("POST", "/api/articles", m{"article_number": " A1 ", "name": "Annan"}, 409, "duplicate")
	c.fails("POST", "/api/articles", m{"article_number": " ", "name": "Annan"}, 422, "invalid")
}

func TestSearchMatchesEveryWord(t *testing.T) {
	c := newClient(t)
	c.article("A1", "Propeller aluminium")
	c.article("A2", "Propeller stål")
	c.article("A3", "Tändstift 100%")
	for query, want := range map[string]int{"": 3, "propeller": 2, "STÅL a2": 1, "%": 1, "_": 0, "ankare": 0} {
		var got []article
		c.do("GET", "/api/articles?q="+url.QueryEscape(query), nil, 200, &got)
		if len(got) != want {
			t.Errorf("search %q: got %d, want %d", query, len(got), want)
		}
	}
	c.fails("GET", "/api/articles?limit=1000", nil, 400, "bad_request")
}

func TestStock(t *testing.T) {
	c := newClient(t)
	a := c.article("A1", "Propeller")
	shelf, box := c.location("Hylla 1"), c.location("Låda 2")
	path := "/api/articles/" + itoa(a.ID)

	c.do("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": 5, "reason": "Inleverans"}, 200, nil)
	c.do("POST", path+"/stock/move", m{"from_location_id": shelf, "to_location_id": box, "quantity": 2}, 200, nil)
	c.do("POST", path+"/stock/count", m{"location_id": shelf, "quantity": 1}, 200, &a)
	if a.TotalQuantity != 3 || len(a.Stock) != 2 || a.Stock[0].Quantity != 1 || a.Stock[1].Quantity != 2 {
		t.Fatalf("got %+v", a)
	}

	c.fails("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": -2}, 409, "insufficient_stock")
	c.fails("POST", path+"/stock/move", m{"from_location_id": shelf, "to_location_id": box, "quantity": 2}, 409, "insufficient_stock")
	c.fails("POST", path+"/stock/move", m{"from_location_id": shelf, "to_location_id": 999, "quantity": 1}, 404, "not_found")
	c.fails("POST", path+"/stock/count", m{"location_id": shelf}, 400, "bad_request")
	c.fails("POST", "/api/articles/999/stock/adjust", m{"location_id": shelf, "delta": 1}, 404, "not_found")

	c.do("GET", path, nil, 200, &a)
	if a.TotalQuantity != 3 {
		t.Fatalf("a refused change altered the stock: %+v", a)
	}

	var history []struct {
		Kind          string
		Delta         int
		QuantityAfter int    `json:"quantity_after"`
		UserName      string `json:"user_name"`
		Reason        string
	}
	c.do("GET", path+"/movements", nil, 200, &history)
	if len(history) != 4 {
		t.Fatalf("got %+v", history)
	}
	if h := history[0]; h.Kind != "count" || h.Delta != -2 || h.QuantityAfter != 1 || h.UserName != "Anna Ek" {
		t.Fatalf("got %+v", h)
	}
	if h := history[3]; h.Kind != "adjust" || h.Reason != "Inleverans" {
		t.Fatalf("got %+v", h)
	}
}

func TestLastPartIsTakenOnce(t *testing.T) {
	c := newClient(t)
	ctx := context.Background()
	a, shelf := c.article("A1", "Propeller"), c.location("Hylla 1")
	c.do("POST", "/api/articles/"+itoa(a.ID)+"/stock/adjust", m{"location_id": shelf, "delta": 1}, 200, nil)

	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { errs[i] = c.store.AdjustStock(ctx, 1, a.ID, shelf, -1, "") })
	}
	wg.Wait()
	taken := 0
	for _, err := range errs {
		if err == nil {
			taken++
		} else if err != store.ErrInsufficientStock {
			t.Errorf("got %v", err)
		}
	}
	if taken != 1 {
		t.Fatalf("taken %d times", taken)
	}
}

func itoa(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}
