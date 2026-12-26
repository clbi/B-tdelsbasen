package httpapi_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestExport(t *testing.T) {
	c := newClient(t)
	a := c.article("IMP-501", "Impeller")
	var shelf struct{ ID int64 }
	c.do("POST", "/api/locations", m{"code": "A1", "name": "Hylla"}, 201, &shelf)
	c.do("POST", fmt.Sprintf("/api/articles/%d/stock/adjust", a.ID), m{"location_id": shelf.ID, "delta": 4}, 200, nil)

	f, err := excelize.OpenReader(bytes.NewReader(c.download("/api/export")))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for cell, want := range map[string]string{"A2": "IMP-501", "F2": "4", "G2": "A1: 4"} {
		if got, err := f.GetCellValue("Artiklar", cell); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", cell, got, err, want)
		}
	}
	if got, err := f.GetCellValue("Lagersaldo", "D2"); err != nil || got != "Hylla" {
		t.Errorf("got the location %q, %v", got, err)
	}
	c.token = "guess"
	c.fails("GET", "/api/export", nil, 401, "not_logged_in")
}
