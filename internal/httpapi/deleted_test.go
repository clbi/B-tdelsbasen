package httpapi_test

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func (c *client) found(path string) (numbers []string) {
	c.t.Helper()
	var all []struct {
		ArticleNumber string `json:"article_number"`
	}
	c.do("GET", path, nil, 200, &all)
	for _, a := range all {
		numbers = append(numbers, a.ArticleNumber)
	}
	return numbers
}

func TestDeletedArticle(t *testing.T) {
	c := newClient(t)
	shelf := c.location("A1")
	a := c.visibleArticle("IMP-1")
	c.article("KVAR", "Kvar")
	path, public := "/api/articles/"+itoa(a.ID), "/delar/api/articles/"+itoa(a.ID)
	c.do("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": 5}, 200, nil)
	c.do("POST", path+"/stock/remove", m{"location_id": shelf, "quantity": 2, "outcome": "sold"}, 200, nil)
	if got := c.upload(a.ID, picture(t, 10)); got != 200 {
		t.Fatalf("upload: got %d", got)
	}
	question := m{"name": "Örjan", "contact": "070-123 45 67", "message": ""}
	c.wantStatus(c.anyone("POST", public+"/inquiries", question), 204)

	var deleted struct {
		DeletedAt string `json:"deleted_at"`
	}
	c.do("POST", path+"/delete", nil, 200, &deleted)
	first := deleted.DeletedAt
	c.do("POST", path+"/delete", nil, 200, &deleted) // a colleague was faster
	if first == "" || deleted.DeletedAt != first {
		t.Errorf("deleted at %q, then %q", first, deleted.DeletedAt)
	}

	if got := c.found("/api/articles"); len(got) != 1 || got[0] != "KVAR" {
		t.Errorf("register: got %v", got)
	}
	if got := c.found("/api/deleted-articles?q=imp"); len(got) != 1 || got[0] != "IMP-1" {
		t.Errorf("deleted: got %v", got)
	}
	for _, p := range []string{public, public + "/image"} {
		c.wantStatus(c.anyone("GET", p, nil), 404)
	}
	c.wantStatus(c.anyone("POST", public+"/inquiries", question), 404)
	if got := c.inquiries(); len(got) != 1 || got[0].ArticleID != nil {
		t.Errorf("inquiries: got %+v", got)
	}
	if text := c.exported(); !strings.Contains(text, "KVAR") {
		t.Error("the export has no articles")
	} else if strings.Contains(text, "IMP-1") {
		t.Error("the export has the deleted article")
	}

	// It can't be changed, but its history is there.
	c.fails("PUT", path, m{"article_number": "IMP-1", "name": "Ny"}, 404, "not_found")
	c.fails("POST", path+"/stock/adjust", m{"location_id": shelf, "delta": 1}, 404, "not_found")
	if got := c.upload(a.ID, picture(t, 10)); got != 404 {
		t.Errorf("upload: got %d", got)
	}
	var history []m
	c.do("GET", path+"/movements", nil, 200, &history)
	if len(history) != 2 {
		t.Errorf("history: got %v", history)
	}

	// What was sold still counts, what is left does not.
	var statistics struct {
		Stock  map[string]int64
		Months []m
	}
	c.do("GET", "/api/statistics", nil, 200, &statistics)
	if statistics.Stock["quantity"] != 0 || len(statistics.Months) != 1 || statistics.Months[0]["sold_ore"] != 200. {
		t.Errorf("statistics: got %+v", statistics)
	}
	if got := c.found("/api/removals"); len(got) != 1 || got[0] != "IMP-1" {
		t.Errorf("removals: got %v", got)
	}

	// The number is free. While someone else has it, the old article can't come back.
	other := c.article("IMP-1", "Samma nummer")
	c.fails("POST", path+"/restore", nil, 409, "duplicate")
	c.do("POST", "/api/articles/"+itoa(other.ID)+"/delete", nil, 200, nil)
	var back article
	c.do("POST", path+"/restore", nil, 200, &back)
	if back.TotalQuantity != 3 || !back.VisibleOnWeb {
		t.Errorf("restored: got %+v", back)
	}
	c.wantStatus(c.anyone("GET", public+"/image", nil), 200)
	c.fails("POST", "/api/articles/999/delete", nil, 404, "not_found")
	c.fails("POST", "/api/articles/999/restore", nil, 404, "not_found")
}

// exported returns all the text in the exported workbook.
func (c *client) exported() string {
	c.t.Helper()
	b := c.download("/api/export")
	workbook, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		c.t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range workbook.File {
		r, err := f.Open()
		if err != nil {
			c.t.Fatal(err)
		}
		if _, err := io.Copy(&all, r); err != nil {
			c.t.Fatal(err)
		}
		r.Close()
	}
	return all.String()
}
