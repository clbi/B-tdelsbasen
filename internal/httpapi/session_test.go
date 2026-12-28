package httpapi_test

import (
	"context"
	"testing"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

const day = 24 * time.Hour

// setTimeLeft makes every session expire after left.
func (c *client) setTimeLeft(left time.Duration) {
	c.t.Helper()
	if _, err := c.db.Exec(context.Background(), `update sessions set expires_at = $1`, time.Now().Add(left)); err != nil {
		c.t.Fatal(err)
	}
}

// wantTimeLeft checks the session that has the longest time left.
func (c *client) wantTimeLeft(want time.Duration) {
	c.t.Helper()
	var expires time.Time
	if err := c.db.QueryRow(context.Background(), `select max(expires_at) from sessions`).Scan(&expires); err != nil {
		c.t.Fatal(err)
	}
	if left := time.Until(expires); (left - want).Abs() > time.Minute {
		c.t.Fatalf("got %v left, want %v", left, want)
	}
}

func TestUseRenewsTheSession(t *testing.T) {
	c := newClient(t)
	c.setTimeLeft(time.Hour)
	c.do("GET", "/api/me", nil, 200, nil)
	c.wantTimeLeft(store.SessionLifetime)

	// Renewed less than a day ago, so nothing is written.
	c.setTimeLeft(store.SessionLifetime - day/2)
	c.do("GET", "/api/me", nil, 200, nil)
	c.wantTimeLeft(store.SessionLifetime - day/2)
}

func TestExpiredSessionIsNotRenewed(t *testing.T) {
	c := newClient(t)
	c.setTimeLeft(-time.Hour)
	c.fails("GET", "/api/me", nil, 401, "not_logged_in")
	c.wantTimeLeft(-time.Hour)
}

func TestUseRenewsTheCookie(t *testing.T) {
	c := newClient(t)
	cookie := c.browserLogin()
	for _, path := range []string{"/client/state", "/api/me"} {
		c.setTimeLeft(time.Hour)
		res := c.browse("GET", path, nil, cookie)
		c.wantStatus(res, 200)
		got := res.Cookies()
		if len(got) != 1 || got[0].Value != cookie.Value || got[0].MaxAge != cookie.MaxAge || got[0].Path != cookie.Path || !got[0].HttpOnly || !got[0].Secure {
			t.Fatalf("%s: got cookies %v", path, got)
		}
		if again := c.browse("GET", path, nil, cookie).Cookies(); len(again) != 0 {
			t.Fatalf("%s: got cookies %v right after renewal", path, again)
		}
	}
}
