package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// browse sends what a browser on the register's own address would.
func (c *client) browse(method, path string, body any, cookie *http.Cookie, header ...string) *http.Response {
	c.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		c.t.Fatal(err)
	}
	req, err := http.NewRequest(method, c.url+"/stmarin"+path, bytes.NewReader(b))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { res.Body.Close() })
	return res
}

func (c *client) browserLogin() *http.Cookie {
	c.t.Helper()
	answer := c.usePasskey(c.device)
	delete(answer, "code_challenge")
	res := c.browse("POST", "/client/login", answer, nil)
	if res.StatusCode != 200 || len(res.Cookies()) != 1 {
		c.t.Fatalf("got %s with cookies %v", res.Status, res.Cookies())
	}
	return res.Cookies()[0]
}

func (c *client) wantStatus(res *http.Response, want int) {
	c.t.Helper()
	if res.StatusCode != want {
		c.t.Fatalf("got %s, want %d", res.Status, want)
	}
}

func TestBrowserLogin(t *testing.T) {
	c := newClient(t)
	cookie := c.browserLogin()
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/stmarin" {
		t.Fatalf("got %v", cookie)
	}
	c.wantStatus(c.browse("GET", "/api/me", nil, cookie), 200)
	c.wantStatus(c.browse("POST", "/api/locations", m{"code": "A1"}, cookie), 201)
	c.wantStatus(c.browse("GET", "/api/me", nil, nil), 401)

	c.wantStatus(c.browse("POST", "/client/logout", nil, cookie), 204)
	c.wantStatus(c.browse("GET", "/api/me", nil, cookie), 401)
	var state struct {
		LoggedIn bool `json:"logged_in"`
	}
	if err := json.NewDecoder(c.browse("GET", "/client/state", nil, cookie).Body).Decode(&state); err != nil || state.LoggedIn {
		t.Fatalf("got %+v, %v", state, err)
	}
}

func TestOtherSitesCannotUseTheCookie(t *testing.T) {
	c := newClient(t)
	cookie := c.browserLogin()
	c.wantStatus(c.browse("POST", "/api/locations", m{"code": "A1"}, cookie, "Sec-Fetch-Site", "cross-site"), 403)
	c.wantStatus(c.browse("POST", "/client/logout", nil, cookie, "Sec-Fetch-Site", "same-site"), 403)
	c.wantStatus(c.browse("GET", "/api/me", nil, cookie), 200)
}

func TestCookieIsOnlyForTheBrowserVersion(t *testing.T) {
	c := newClient(t)
	req, _ := http.NewRequest("GET", c.url+"/api/me", nil)
	req.AddCookie(c.browserLogin())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	c.wantStatus(res, 401)
}
