// Package desktop is the part of the Windows client that runs outside the web
// view. It serves the user interface, keeps the session and passes requests on
// to the API, so that the session token never reaches the web view.
package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Settings keeps what the client remembers between runs.
type Settings interface {
	// Load returns empty strings for what has not been saved.
	Load() (server, token string, err error)
	SaveServer(server string) error
	// SaveToken forgets the token when it is empty.
	SaveToken(token string) error
	// LastBackup is when this computer last saved a backup, or zero.
	LastBackup() (time.Time, error)
	SaveLastBackup(t time.Time) error
}

type App struct {
	// Set these before the first request. Updates is nil if the program can't update itself.
	Version string
	Updates Updates

	settings    Settings
	openBrowser func(url string) error
	drives      func() ([]Drive, error)
	proxy       http.Handler
	assets      http.Handler

	mu          sync.Mutex
	server      *url.URL // nil until chosen
	token       string
	cancelLogin context.CancelFunc
	autoFailure string // code of the latest automatic backup, if it failed

	backupMu sync.Mutex // held while a backup is saved
}

// New takes drives to find the USB drives that are plugged in. See Drives.
func New(settings Settings, assets fs.FS, openBrowser func(url string) error, drives func() ([]Drive, error)) (*App, error) {
	server, token, err := settings.Load()
	if err != nil {
		return nil, err
	}
	a := &App{
		settings:    settings,
		openBrowser: openBrowser,
		drives:      drives,
		token:       token,
		assets:      http.FileServerFS(assets),
		cancelLogin: func() {},
	}
	if server != "" {
		if a.server, err = parseServer(server); err != nil {
			slog.Warn("ignoring the saved server address", "error", err)
		}
	}
	a.proxy = &httputil.ReverseProxy{
		Rewrite:      a.rewrite,
		ErrorHandler: unreachable,
	}
	return a, nil
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/"):
		if server, _ := a.connection(); server == nil {
			writeError(w, http.StatusServiceUnavailable, "no_server", "choose a server first")
			return
		}
		a.proxy.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/client/"):
		a.serveClient(w, r)
	default:
		a.assets.ServeHTTP(w, r)
	}
}

func (a *App) serveClient(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /client/state":
		a.writeState(w)
	case "PUT /client/server":
		a.chooseServer(w, r)
	case "POST /client/login":
		a.login(w, r)
	case "POST /client/login/cancel":
		a.mu.Lock()
		a.cancelLogin()
		a.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case "POST /client/logout":
		a.logout(w, r)
	case "GET /client/drives":
		a.listDrives(w)
	case "GET /client/backup":
		a.writeBackupStatus(w)
	case "POST /client/backup":
		a.backup(w, r)
	case "GET /client/backups":
		a.listBackups(w, r)
	case "POST /client/restore":
		a.restore(w, r)
	case "GET /client/update":
		a.writeUpdateStatus(w)
	case "POST /client/update":
		a.restartToUpdate(w)
	default:
		http.NotFound(w, r)
	}
}

func (a *App) connection() (server *url.URL, token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.server, a.token
}

func (a *App) writeState(w http.ResponseWriter) {
	server, token := a.connection()
	state := struct {
		Server   string `json:"server"`
		LoggedIn bool   `json:"logged_in"`
		Version  string `json:"version,omitempty"`
	}{LoggedIn: token != "", Version: a.Version}
	if server != nil {
		state.Server = server.String()
	}
	writeJSON(w, http.StatusOK, state)
}

func parseServer(address string) (*url.URL, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && local)) {
		return nil, errors.New("the address must be https and a host name only")
	}
	return u, nil
}

func (a *App) chooseServer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Server string `json:"server"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	server, err := parseServer(in.Server)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_server", err.Error())
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", server.String()+"/healthz", nil)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_server", err.Error())
		return
	}
	res, err := httpClient.Do(req)
	if err != nil {
		unreachable(w, r, err)
		return
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		writeError(w, http.StatusBadGateway, "wrong_server", "the address does not answer like the register does")
		return
	}

	a.mu.Lock()
	changed := a.server == nil || *a.server != *server
	a.mu.Unlock()
	if changed {
		// A token must not be sent to any other server than the one that gave it.
		if err := a.setToken(""); err != nil {
			internalError(w, err)
			return
		}
	}
	if err := a.settings.SaveServer(server.String()); err != nil {
		internalError(w, err)
		return
	}
	a.mu.Lock()
	a.server = server
	a.mu.Unlock()
	a.writeState(w)
}

func (a *App) setToken(token string) error {
	a.mu.Lock()
	a.token = token
	a.mu.Unlock()
	return a.settings.SaveToken(token)
}

func (a *App) rewrite(r *httputil.ProxyRequest) {
	server, token := a.connection()
	r.SetURL(server)
	// What the web view adds is of no use to the API.
	for name := range r.Out.Header {
		if name != "Content-Type" && name != "Accept" {
			delete(r.Out.Header, name)
		}
	}
	if token != "" {
		r.Out.Header.Set("Authorization", "Bearer "+token)
	}
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	server, token := a.connection()
	if server != nil && token != "" {
		// This computer forgets the session even if the server can't be told.
		req, err := http.NewRequestWithContext(r.Context(), "POST", server.String()+"/api/logout", nil)
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+token)
			if res, err := httpClient.Do(req); err == nil {
				res.Body.Close()
			} else {
				slog.Warn("could not end the session on the server", "error", err)
			}
		}
	}
	if err := a.setToken(""); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func unreachable(w http.ResponseWriter, _ *http.Request, err error) {
	slog.Warn("server unreachable", "error", err)
	writeError(w, http.StatusBadGateway, "unreachable", "the server can't be reached")
}

func internalError(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
