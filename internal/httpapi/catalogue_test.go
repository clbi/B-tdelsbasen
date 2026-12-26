package httpapi_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"strings"
	"testing"
)

// anyone sends a request without being logged in.
func (c *client) anyone(method, path string, body any) *http.Response {
	c.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		c.t.Fatal(err)
	}
	req, err := http.NewRequest(method, c.url+path, bytes.NewReader(b))
	if err != nil {
		c.t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { res.Body.Close() })
	return res
}

func (c *client) upload(articleID int64, body []byte) int {
	c.t.Helper()
	req, err := http.NewRequest("PUT", c.url+"/api/articles/"+itoa(articleID)+"/image", bytes.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func picture(t *testing.T, width int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, width, 10)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCatalogueShowsOnlyWhatCustomersMaySee(t *testing.T) {
	c := newClient(t)
	hidden := c.article("HID-1", "Impeller hemlig")
	in := m{"article_number": "IMP-1", "name": "Impeller", "price_ore": 34900, "purchase_price_ore": 1234567, "visible_on_web": true}
	var shown article
	c.do("POST", "/api/articles", in, 201, &shown)
	shelf := c.location("Hemlig hylla")
	c.do("POST", "/api/articles/"+itoa(shown.ID)+"/stock/adjust", m{"location_id": shelf, "delta": 7777777}, 200, nil)
	for _, id := range []int64{hidden.ID, shown.ID} {
		if got := c.upload(id, picture(t, 20)); got != 200 {
			t.Fatalf("upload: got %d", got)
		}
	}

	for _, path := range []string{"/delar/api/articles", "/delar/api/articles?q=impeller", "/delar/api/articles/" + itoa(shown.ID)} {
		res := c.anyone("GET", path, nil)
		b, _ := io.ReadAll(res.Body)
		body := string(b)
		if res.StatusCode != 200 || !strings.Contains(body, "IMP-1") || !strings.Contains(body, `"in_stock":true`) {
			t.Fatalf("%s: got %s %s", path, res.Status, body)
		}
		// The numbers are longer than any in a timestamp, so they are not found there by chance.
		for _, secret := range []string{"HID-1", "1234567", "7777777", "purchase", "ylla"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s reveals %q: %s", path, secret, body)
			}
		}
	}
	c.wantStatus(c.anyone("GET", "/delar/api/articles/"+itoa(shown.ID)+"/image", nil), 200)
	c.wantStatus(c.anyone("GET", "/delar/api/articles/"+itoa(hidden.ID), nil), 404)
	c.wantStatus(c.anyone("GET", "/delar/api/articles/"+itoa(hidden.ID)+"/image", nil), 404)
	c.wantStatus(c.anyone("GET", "/api/articles/"+itoa(shown.ID)+"/image", nil), 401)
	c.wantStatus(c.anyone("GET", "/delar/api/users", nil), 404)

	in["visible_on_web"] = false
	c.do("PUT", "/api/articles/"+itoa(shown.ID), in, 200, nil)
	c.wantStatus(c.anyone("GET", "/delar/api/articles/"+itoa(shown.ID), nil), 404)
	c.wantStatus(c.anyone("GET", "/delar/api/articles/"+itoa(shown.ID)+"/image", nil), 404)
}

func TestArticleImage(t *testing.T) {
	c := newClient(t)
	path := "/api/articles/" + itoa(c.article("A1", "Propeller").ID)
	type withImage struct {
		ImageUpdatedAt *string `json:"image_updated_at"`
	}
	var a withImage
	c.do("GET", path, nil, 200, &a)
	if a.ImageUpdatedAt != nil {
		t.Fatal("has a picture already")
	}
	for name, test := range map[string]struct {
		body []byte
		want int
	}{
		"html":      {[]byte("<script>"), 422},
		"too wide":  {picture(t, 3000), 422},
		"too large": {append(picture(t, 20), make([]byte, 600_000)...), 400},
	} {
		if got := c.upload(1, test.body); got != test.want {
			t.Errorf("%s: got %d, want %d", name, got, test.want)
		}
	}
	if got := c.upload(999, picture(t, 20)); got != 404 {
		t.Errorf("unknown article: got %d", got)
	}
	for _, width := range []int{20, 30} {
		if got := c.upload(1, picture(t, width)); got != 200 {
			t.Fatalf("got %d", got)
		}
		if got := c.download(path + "/image"); !bytes.Equal(got, picture(t, width)) {
			t.Fatal("got another picture")
		}
	}
	c.do("GET", path, nil, 200, &a)
	if a.ImageUpdatedAt == nil {
		t.Fatal("the picture is not mentioned")
	}
	c.do("POST", path+"/image/delete", nil, 200, nil)
	c.fails("GET", path+"/image", nil, 404, "not_found")
}

func TestCatalogueAddresses(t *testing.T) {
	c := newClient(t)
	direct := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string]string{
		"/delar":             "/",
		"/delar/":            "/",
		"/delar/?q=impeller": "/?q=impeller",
		"/delar/12":          "/12",
		"/stmarin":           "/stmarin/",
		"/delar/x":           "",
		"/delar/%2Fevil.se":  "",
	} {
		res, err := direct.Get(c.url + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("Location"); got != want {
			t.Errorf("%s leads to %q, want %q", path, got, want)
		}
	}
	// The catalogue at the root must not open or hide anything else.
	c.wantStatus(c.anyone("GET", "/api/articles", nil), 401)
	c.wantStatus(c.anyone("GET", "/healthz", nil), 204)
	c.wantStatus(c.anyone("GET", "/login", nil), 200)
	c.wantStatus(c.anyone("GET", "/api/nothing", nil), 404)
}
