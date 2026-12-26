package httpapi_test

import (
	"strings"
	"testing"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

type inquiry struct {
	ID            int64
	Name          string
	ArticleNumber string `json:"article_number"`
	ArticleID     *int64 `json:"article_id"`
	Status        string
}

func (c *client) inquiries() (all []inquiry) {
	c.t.Helper()
	c.do("GET", "/api/inquiries", nil, 200, &all)
	return all
}

func (c *client) visibleArticle(number string) article {
	c.t.Helper()
	var a article
	c.do("POST", "/api/articles", m{"article_number": number, "name": "Impeller", "price_ore": 100, "visible_on_web": true}, 201, &a)
	return a
}

func TestInquiry(t *testing.T) {
	c := newClient(t)
	shown, hidden := c.visibleArticle("IMP-1"), c.article("HID-1", "Dold")
	path := "/delar/api/articles/" + itoa(shown.ID) + "/inquiries"
	in := m{"name": " Örjan ", "contact": "070-123 45 67", "message": "Passar den?"}
	c.wantStatus(c.anyone("POST", path, in), 204)
	c.wantStatus(c.anyone("POST", "/delar/api/articles/"+itoa(hidden.ID)+"/inquiries", in), 404)
	c.wantStatus(c.anyone("POST", path, m{"name": " ", "contact": "070", "message": ""}), 422)
	c.wantStatus(c.anyone("POST", path, m{"name": "A", "contact": "070", "message": strings.Repeat("a", 2001)}), 422)
	c.wantStatus(c.anyone("POST", path, m{"name": "Robot", "contact": "x", "message": "x", "website": "x"}), 204)

	all := c.inquiries()
	if len(all) != 1 || all[0].Name != "Örjan" || all[0].ArticleNumber != "IMP-1" || all[0].ArticleID == nil || all[0].Status != "new" {
		t.Fatalf("got %+v", all)
	}
	var count struct{ New int }
	c.do("GET", "/api/inquiries/count", nil, 200, &count)
	if count.New != 1 {
		t.Fatalf("got %+v", count)
	}
	one := "/api/inquiries/" + itoa(all[0].ID)
	for _, status := range []string{"answered", "closed", "closed", "new"} {
		c.do("PUT", one, m{"status": status}, 204, nil)
		if got := c.inquiries()[0].Status; got != status {
			t.Fatalf("got %q, want %q", got, status)
		}
	}
	c.fails("PUT", one, m{"status": "lost"}, 422, "invalid")
	c.fails("PUT", "/api/inquiries/999", m{"status": "new"}, 404, "not_found")
	c.do("POST", one+"/delete", nil, 204, nil)
	if got := c.inquiries(); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestFloodOfInquiriesIsStopped(t *testing.T) {
	c := newClient(t)
	a := c.visibleArticle("IMP-1")
	in := store.InquiryInput{Name: "A", Contact: "070"}
	for range 30 {
		if err := c.store.CreateInquiry(t.Context(), a.ID, in); err != nil {
			t.Fatal(err)
		}
	}
	c.wantStatus(c.anyone("POST", "/delar/api/articles/"+itoa(a.ID)+"/inquiries", m{"name": "A", "contact": "070", "message": ""}), 429)
}
