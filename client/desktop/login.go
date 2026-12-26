package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const loginTimeout = 5 * time.Minute

var httpClient = &http.Client{Timeout: 20 * time.Second}

// login opens the login page in the browser and answers when the person has
// logged in there, has cancelled, or has taken too long.
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	server, _ := a.connection()
	if server == nil {
		writeError(w, http.StatusServiceUnavailable, "no_server", "choose a server first")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), loginTimeout)
	defer cancel()
	a.mu.Lock()
	a.cancelLogin() // an earlier attempt that was left hanging
	a.cancelLogin = cancel
	a.mu.Unlock()

	token, err := a.browserLogin(ctx, server.String())
	switch {
	case ctx.Err() != nil:
		writeError(w, http.StatusRequestTimeout, "login_cancelled", "the login was cancelled or took too long")
		return
	case errors.Is(err, errRefused):
		writeError(w, http.StatusUnauthorized, "login_failed", err.Error())
		return
	case err != nil:
		unreachable(w, r, err)
		return
	}
	if err := a.setToken(token); err != nil {
		internalError(w, err)
		return
	}
	a.writeState(w)
}

var errRefused = errors.New("the server refused the login")

// browserLogin follows RFC 8252: the code comes back on the loopback
// interface, and the verifier shows that this program asked for it.
func (a *App) browserLogin(ctx context.Context, server string) (token string, err error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	verifier, state := rand.Text()+rand.Text(), rand.Text()
	codes := make(chan string, 1)
	srv := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler:           callback(state, codes),
	}
	go srv.Serve(listener)
	defer func() {
		// Lets the page that says "you're logged in" reach the browser first.
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	sum := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"port":           {strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)},
		"state":          {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	if err := a.openBrowser(server + "/login?" + query.Encode()); err != nil {
		return "", fmt.Errorf("open the browser: %w", err)
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case code := <-codes:
		return startSession(ctx, server, code, verifier)
	}
}

func callback(state string, codes chan<- string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 || q.Get("code") == "" {
			http.Error(w, "Inloggningen hör inte till det här programmet. Försök igen.", http.StatusBadRequest)
			return
		}
		select {
		case codes <- q.Get("code"):
		default: // the page was reloaded
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		h.Set("Connection", "close")
		fmt.Fprint(w, loggedInPage)
	})
	return mux
}

const loggedInPage = `<!doctype html>
<html lang="sv">
<meta charset="utf-8">
<title>Inloggad | Båtdelsbasen</title>
<style>
body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #0d1726; color: #f2f2f2; font: 16px/1.5 Inter, "Segoe UI", sans-serif; text-align: center }
h1 { text-transform: uppercase }
</style>
<main><h1>Du är inloggad</h1><p>Stäng den här fliken och gå tillbaka till Båtdelsbasen.</p></main>
</html>
`

func startSession(ctx context.Context, server, code, verifier string) (token string, err error) {
	body, err := json.Marshal(map[string]string{"code": code, "code_verifier": verifier})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", server+"/api/sessions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: %s", errRefused, res.Status)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", errRefused
	}
	return out.Token, nil
}
