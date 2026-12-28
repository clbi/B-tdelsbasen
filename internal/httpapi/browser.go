package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/auth"
	"github.com/clbi/B-tdelsbasen/internal/store"
	"github.com/clbi/B-tdelsbasen/internal/webapp"
)

// addBrowserVersion serves the register to browsers. Everything it needs is
// under auth.WebPath, so a proxy can pass on that path alone. The session is
// in a cookie that scripts can't read, and /client/ answers the same requests
// as the Windows client does.
func (a *api) addBrowserVersion(mux *http.ServeMux) {
	local := http.NewServeMux()
	local.HandleFunc("GET /client/state", a.withoutUser(a.browserState))
	local.HandleFunc("POST /client/login", a.withoutUser(a.browserLogin))
	local.HandleFunc("POST /client/logout", a.withoutUser(a.browserLogout))
	local.HandleFunc("GET /register", servePage("register.html"))
	local.HandleFunc("GET /auth.js", servePage("auth.js"))
	local.HandleFunc("GET /auth.css", servePage("auth.css"))
	local.Handle("/api/", a.withCookie(mux))
	local.Handle("/", webapp.Handler())

	// Cookies are sent by themselves, so requests that other sites start must be refused.
	protected := http.NewCrossOriginProtection().Handler(local)
	mux.Handle(auth.WebPath+"/", http.StripPrefix(auth.WebPath, protected))
	// Otherwise the catalogue would take it for one of its own addresses.
	mux.Handle("GET "+auth.WebPath, http.RedirectHandler(auth.WebPath+"/", http.StatusMovedPermanently))
}

func (a *api) cookieName() string {
	if a.auth.HTTPS() {
		return "__Secure-session"
	}
	return "session" // Safari refuses secure cookies from http://localhost
}

func (a *api) sessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     a.cookieName(),
		Value:    token,
		Path:     auth.WebPath,
		MaxAge:   maxAge,
		Secure:   a.auth.HTTPS(),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

func (a *api) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, a.sessionCookie(token, int(store.SessionLifetime.Seconds())))
}

func (a *api) cookieToken(r *http.Request) string {
	c, err := r.Cookie(a.cookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

// useSession finds the user of the session. When that renews the session, a
// browser gets its cookie renewed too.
func (a *api) useSession(w http.ResponseWriter, r *http.Request, token string) (store.User, error) {
	u, renewed, err := a.store.UseSession(r.Context(), token)
	if renewed && a.cookieToken(r) == token {
		a.setSessionCookie(w, token)
	}
	return u, err
}

// withCookie lets the session cookie stand in for the bearer token.
func (a *api) withCookie(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+a.cookieToken(r))
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

type browserState struct {
	LoggedIn bool `json:"logged_in"`
}

func (a *api) browserState(w http.ResponseWriter, r *http.Request) error {
	_, err := a.useSession(w, r, a.cookieToken(r))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, browserState{err == nil})
}

func (a *api) browserLogin(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		CeremonyID string          `json:"ceremony_id"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	token, err := a.auth.Login(r.Context(), in.CeremonyID, in.Credential)
	if err != nil {
		return err
	}
	a.setSessionCookie(w, token)
	return writeJSON(w, http.StatusOK, browserState{true})
}

func (a *api) browserLogout(w http.ResponseWriter, r *http.Request) error {
	if err := a.store.Logout(r.Context(), a.cookieToken(r)); err != nil {
		return err
	}
	http.SetCookie(w, a.sessionCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
	return nil
}
