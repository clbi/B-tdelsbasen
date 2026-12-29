package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zalando/go-keyring"
)

type memory struct {
	server, token string
	lastBackup    time.Time
}

func (m *memory) Load() (string, string, error) { return m.server, m.token, nil }
func (m *memory) SaveServer(s string) error     { m.server = s; return nil }
func (m *memory) SaveToken(t string) error      { m.token = t; return nil }

func (m *memory) LastBackup() (time.Time, error)   { return m.lastBackup, nil }
func (m *memory) SaveLastBackup(t time.Time) error { m.lastBackup = t; return nil }

// fakeAPI answers like the API and remembers what it was sent.
type fakeAPI struct {
	*httptest.Server
	challenge string
	seen      []*http.Request
}

func newAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.seen = append(f.seen, r)
		switch r.URL.Path {
		case "/healthz", "/api/logout":
			w.WriteHeader(204)
		case "/api/sessions":
			var in struct {
				Code     string
				Verifier string `json:"code_verifier"`
			}
			json.NewDecoder(r.Body).Decode(&in)
			sum := sha256.Sum256([]byte(in.Verifier))
			if in.Code != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
				w.WriteHeader(401)
				return
			}
			io.WriteString(w, `{"token":"secret"}`)
		default:
			io.WriteString(w, `[]`)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAPI) last() *http.Request { return f.seen[len(f.seen)-1] }

// browser logs in on the page it is sent to and follows the way back.
func (f *fakeAPI) browser(t *testing.T, code string, change func(url.Values)) func(string) error {
	return func(address string) error {
		u, err := url.Parse(address)
		if err != nil || !strings.HasPrefix(address, f.URL+"/login?") {
			t.Errorf("opened %q", address)
		}
		q := u.Query()
		f.challenge = q.Get("code_challenge")
		back := url.Values{"code": {code}, "state": {q.Get("state")}}
		if change != nil {
			change(back)
		}
		go func() {
			res, err := http.Get("http://127.0.0.1:" + q.Get("port") + "/callback?" + back.Encode())
			if err == nil {
				res.Body.Close()
			}
		}()
		return nil
	}
}

func newApp(t *testing.T, m *memory, browser func(string) error) *App {
	t.Helper()
	a, err := New(m, fstest.MapFS{"index.html": {Data: []byte("ui")}}, browser, func() ([]Drive, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func do(a *App, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Cookie", "from=webview")
	r.Header.Set("Origin", "http://wails.localhost")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

func TestLoginGivesASessionThatRequestsUse(t *testing.T) {
	api := newAPI(t)
	m := &memory{server: api.URL}
	a := newApp(t, m, api.browser(t, "good", nil))
	if w := do(a, "POST", "/client/login", ""); w.Code != 200 || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if m.token != "secret" {
		t.Fatal("the session was not saved")
	}
	if w := do(a, "GET", "/api/articles?q=x", ""); w.Code != 200 {
		t.Fatalf("got %d", w.Code)
	}
	r := api.last()
	if r.Header.Get("Authorization") != "Bearer secret" || r.URL.String() != "/api/articles?q=x" {
		t.Fatalf("got %s %v", r.URL, r.Header)
	}
	if r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
		t.Fatalf("passed on the web view's headers: %v", r.Header)
	}
	do(a, "POST", "/client/logout", "")
	if m.token != "" || api.last().URL.Path != "/api/logout" {
		t.Fatal("still logged in")
	}
}

func TestRefusedLogin(t *testing.T) {
	api := newAPI(t)
	a := newApp(t, &memory{server: api.URL}, api.browser(t, "bad", nil))
	if w := do(a, "POST", "/client/login", ""); w.Code != 401 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestCallbackWithWrongStateIsIgnored(t *testing.T) {
	api := newAPI(t)
	m := &memory{server: api.URL}
	a := newApp(t, m, api.browser(t, "good", func(v url.Values) { v.Set("state", "guess") }))
	done := make(chan int)
	go func() { done <- do(a, "POST", "/client/login", "").Code }()
	select {
	case code := <-done:
		t.Fatalf("login ended with %d", code)
	case <-time.After(200 * time.Millisecond):
	}
	do(a, "POST", "/client/login/cancel", "")
	if code := <-done; code != 408 || m.token != "" {
		t.Fatalf("got %d, token %q", code, m.token)
	}
}

func TestChangingServerForgetsTheSession(t *testing.T) {
	first, second := newAPI(t), newAPI(t)
	m := &memory{server: first.URL, token: "secret"}
	a := newApp(t, m, nil)
	if w := do(a, "PUT", "/client/server", `{"server":"`+first.URL+`/"}`); w.Code != 200 || m.token != "secret" {
		t.Fatalf("same server: got %d, token %q", w.Code, m.token)
	}
	if w := do(a, "PUT", "/client/server", `{"server":"`+second.URL+`"}`); w.Code != 200 {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	do(a, "GET", "/api/me", "")
	if m.token != "" || second.last().Header.Get("Authorization") != "" {
		t.Fatal("the new server was sent the old server's session")
	}
}

func TestServerAddress(t *testing.T) {
	for in, want := range map[string]string{
		"register.example.se":         "https://register.example.se",
		" https://a.example.se/ ":     "https://a.example.se",
		"http://localhost:8080":       "http://localhost:8080",
		"http://register.example.se":  "",
		"https://a.example.se/annat":  "",
		"https://user@a.example.se":   "",
		"":                            "",
		"javascript:alert(1)":         "",
		"file:///C:/Windows/calc.exe": "",
	} {
		u, err := parseServer(in)
		if got := ""; err == nil {
			got = u.String()
			if got != want {
				t.Errorf("%q: got %q, want %q", in, got, want)
			}
		} else if want != "" {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestWithoutServer(t *testing.T) {
	a := newApp(t, &memory{}, nil)
	if w := do(a, "GET", "/api/me", ""); w.Code != 503 {
		t.Errorf("got %d", w.Code)
	}
	if w := do(a, "GET", "/", ""); w.Body.String() != "ui" {
		t.Errorf("got %q", w.Body)
	}
}

func TestUserSettings(t *testing.T) {
	keyring.MockInit()
	s := UserSettings{t.TempDir() + "/new"}
	if server, token, err := s.Load(); server != "" || token != "" || err != nil {
		t.Fatal(server, token, err)
	}
	if err := s.SaveToken(""); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 12, 26, 14, 5, 0, 0, time.UTC)
	s.SaveLastBackup(when)
	s.SaveServer("https://a.example.se")
	if got, err := s.LastBackup(); !got.Equal(when) || err != nil {
		t.Fatal(got, err)
	}
	s.SaveToken("secret")
	if server, token, err := s.Load(); server != "https://a.example.se" || token != "secret" || err != nil {
		t.Fatal(server, token, err)
	}
	s.SaveToken("")
	if _, token, _ := s.Load(); token != "" {
		t.Fatal(token)
	}
}

type updates struct {
	ready     string
	restarted bool
}

func (u *updates) Status() (string, string)      { return u.ready, "downloading" }
func (u *updates) Restart(context.Context) error { u.restarted = true; return nil }

func TestUpdate(t *testing.T) {
	a := newApp(t, &memory{}, nil)
	if w := do(a, "GET", "/client/update", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"ready":"","starting":""}` {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	u := &updates{}
	a.Updates = u
	if w := do(a, "POST", "/client/update", ""); w.Code != 409 || u.restarted {
		t.Fatalf("got %d", w.Code)
	}
	u.ready = "1.2.10"
	if w := do(a, "GET", "/client/update", ""); strings.TrimSpace(w.Body.String()) != `{"ready":"1.2.10","starting":"downloading"}` {
		t.Fatalf("got %s", w.Body)
	}
	if w := do(a, "POST", "/client/update", ""); w.Code != 204 || !u.restarted {
		t.Fatalf("got %d", w.Code)
	}
}
