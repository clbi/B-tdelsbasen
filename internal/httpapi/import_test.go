package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

// post sends the body as it is.
func (c *client) post(path string, body []byte, wantStatus int, out any) {
	c.t.Helper()
	req, err := http.NewRequest("POST", c.url+path, bytes.NewReader(body))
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
		c.t.Fatalf("POST %s: got %d %s, want %d", path, res.StatusCode, raw, wantStatus)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		c.t.Fatal(err)
	}
}

func list(t *testing.T, rows ...[]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, row := range append([][]any{{"Artikelnummer", "Benämning", "Pris", "Låda ", "Antal"}}, rows...) {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type plan struct {
	New []struct {
		ArticleNumber string `json:"article_number"`
		Name          string
	}
	NewLocations []string `json:"new_locations"`
	Changed      []struct {
		ArticleNumber string `json:"article_number"`
		Changes       []struct {
			Field        string
			LocationCode string `json:"location_code"`
			From, To     any
		}
	}
	Unchanged   int
	Fingerprint string
	Skipped     []struct{ Code string }
}

func (c *client) preview(file []byte) (p plan) {
	c.t.Helper()
	c.post("/api/import/preview", file, 200, &p)
	return p
}

type imported struct{ Created, Changed int }

func (c *client) importFile(file []byte, update string) (done imported) {
	c.t.Helper()
	c.post("/api/import?update="+update+"&fingerprint="+c.preview(file).Fingerprint, file, 200, &done)
	return done
}

func (c *client) find(number string) article {
	c.t.Helper()
	var found []article
	c.do("GET", "/api/articles?q="+number, nil, 200, &found)
	if len(found) != 1 {
		c.t.Fatalf("found %d of %s", len(found), number)
	}
	c.do("GET", "/api/articles/"+itoa(found[0].ID), nil, 200, &found[0])
	return found[0]
}

func TestImport(t *testing.T) {
	c := newClient(t)
	file := list(t,
		[]any{"RING-1", "O-ring", 138, 1, 2},
		[]any{"BULT-2", nil, nil, nil, 4},
		[]any{"LOCK-3", "Lock", 50, 1},
		[]any{"FEL-4", "Lock", 50, 1, 1}, []any{"FEL-4", "Filter", 50, 1, 1},
	)
	p := c.preview(file)
	if len(p.New) != 3 || p.New[1].Name != "BULT-2" || !reflect.DeepEqual(p.NewLocations, []string{"1", "Utan låda"}) || len(p.Skipped) != 1 {
		t.Fatalf("got the plan %+v", p)
	}
	var none []article
	if c.do("GET", "/api/articles", nil, 200, &none); len(none) != 0 {
		t.Fatal("the preview added articles")
	}
	if got := c.importFile(file, "false"); got != (imported{3, 0}) {
		t.Fatalf("got %+v", got)
	}
	ring := c.find("RING-1")
	if ring.Name != "O-ring" || *ring.PriceOre != 13800 || ring.VisibleOnWeb || len(ring.Stock) != 1 || ring.Stock[0].LocationCode != "1" || ring.Stock[0].Quantity != 2 {
		t.Errorf("got %+v", ring)
	}
	if bolt := c.find("BULT-2"); bolt.PriceOre != nil || bolt.Stock[0].LocationCode != "Utan låda" {
		t.Errorf("got %+v", bolt)
	}
	var history []struct {
		Kind, Reason string
		Delta        int
	}
	c.do("GET", "/api/articles/"+itoa(ring.ID)+"/movements", nil, 200, &history)
	if len(history) != 1 || history[0].Kind != "count" || history[0].Reason != "Import från Excel" || history[0].Delta != 2 {
		t.Errorf("got the history %+v", history)
	}

	// The same file again changes nothing, and neither does the register's own export.
	for _, again := range [][]byte{file, c.download("/api/export")} {
		if p := c.preview(again); len(p.New) != 0 || len(p.Changed) != 0 || p.Unchanged != 3 {
			t.Errorf("got the plan %+v", p)
		}
	}
}

func TestImportChangesArticlesOnlyWhenAsked(t *testing.T) {
	c := newClient(t)
	c.importFile(list(t, []any{"RING-1", "O-ring", 138, 1, 2}, []any{"BULT-2", "Bult", 10, 1, 4}), "false")
	c.importFile(list(t, []any{"BULT-2", nil, nil, 2, 1}), "true")
	file := list(t, []any{"ring-1", nil, 150, nil, 0}, []any{"BULT-2", nil, nil, nil, 9}, []any{"NY-3", "Ny"})

	p := c.preview(file)
	if len(p.Changed) != 1 || p.Unchanged != 1 || len(p.Changed[0].Changes) != 2 {
		t.Fatalf("got the plan %+v", p)
	}
	if q := p.Changed[0].Changes[1]; q.Field != "quantity" || q.LocationCode != "1" || q.From != 2.0 || q.To != 0.0 {
		t.Errorf("got the change %+v", q)
	}
	if got := c.importFile(file, "false"); got != (imported{1, 0}) {
		t.Errorf("got %+v", got)
	}
	if ring := c.find("RING-1"); *ring.PriceOre != 13800 || ring.TotalQuantity != 2 {
		t.Errorf("changed without being asked: %+v", ring)
	}
	if got := c.importFile(file, "true"); got != (imported{0, 1}) {
		t.Errorf("got %+v", got)
	}
	if ring := c.find("RING-1"); ring.Name != "O-ring" || *ring.PriceOre != 15000 || ring.TotalQuantity != 0 {
		t.Errorf("got %+v", ring)
	}
	if bolt := c.find("BULT-2"); bolt.TotalQuantity != 5 {
		t.Errorf("got %+v, want it left alone since it is at two locations", bolt)
	}
}

func TestImportFollowsItsPreview(t *testing.T) {
	c := newClient(t)
	file := list(t, []any{"RING-1", "O-ring", 138, 1, 2})
	p := c.preview(file)
	c.article("RING-1", "Tätning")
	var e struct{ Code string }
	c.post("/api/import?update=true&fingerprint="+p.Fingerprint, file, 409, &e)
	if e.Code != "register_changed" || c.find("RING-1").Name != "Tätning" {
		t.Errorf("got %q", e.Code)
	}
	c.post("/api/import/preview", []byte("semester.jpg"), 422, &e)
	if e.Code != "bad_workbook" {
		t.Errorf("got %q", e.Code)
	}
	c.post("/api/import/preview", make([]byte, 11<<20), 422, &e)
	if e.Code != "workbook_too_big" {
		t.Errorf("got %q", e.Code)
	}
}

func TestImportLeavesTheStockOfKitsAlone(t *testing.T) {
	c := newClient(t)
	kit, bolt := c.article("SATS", "Sats"), c.article("BULT", "Bult")
	c.do("PUT", "/api/articles/"+itoa(kit.ID)+"/parts", m{"parts": []m{part(bolt.ID, 2)}}, 200, nil)
	c.add(bolt.ID, c.location("1"), 6)
	if p := c.preview(c.download("/api/export")); len(p.Changed) != 0 || p.Unchanged != 2 {
		t.Errorf("got the plan %+v", p)
	}
	c.importFile(list(t, []any{"SATS", "Servicesats", 100, 1, 7}), "true")
	if got := c.find("SATS"); got.Name != "Servicesats" || got.TotalQuantity != 3 {
		t.Errorf("got %+v", got)
	}
}
