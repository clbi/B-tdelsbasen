// Package httpapi serves the register over HTTP as JSON.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

const (
	maxBodyBytes = 1 << 20
	defaultLimit = 50
	maxLimit     = 200
)

type api struct{ store *store.Store }

// userHandler handles a request from a logged in member of staff.
type userHandler func(w http.ResponseWriter, r *http.Request, u store.User) error

func New(s *store.Store) http.Handler {
	a := &api{s}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("POST /api/login", a.login)
	staff := func(pattern string, h userHandler) { mux.HandleFunc(pattern, a.requireUser(h)) }

	staff("POST /api/logout", a.logout)
	staff("GET /api/me", a.me)

	staff("GET /api/articles", a.searchArticles)
	staff("POST /api/articles", a.createArticle)
	staff("GET /api/articles/{id}", a.getArticle)
	staff("PUT /api/articles/{id}", a.updateArticle)
	staff("GET /api/articles/{id}/movements", a.movements)
	staff("POST /api/articles/{id}/stock/adjust", a.adjustStock)
	staff("POST /api/articles/{id}/stock/count", a.countStock)
	staff("POST /api/articles/{id}/stock/move", a.moveStock)

	staff("GET /api/locations", a.listLocations)
	staff("POST /api/locations", a.createLocation)
	staff("PUT /api/locations/{id}", a.updateLocation)
	return mux
}

func (a *api) health(w http.ResponseWriter, r *http.Request) {
	if err := a.store.Ping(r.Context()); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func bearerToken(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token
}

func (a *api) requireUser(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := a.store.UserByToken(r.Context(), bearerToken(r))
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusUnauthorized, errorBody{"not_logged_in", "log in first"})
			return
		}
		if err == nil {
			err = h(w, r, u)
		}
		if err != nil {
			writeError(w, r, err)
		}
	}
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	token, u, err := a.store.Login(r.Context(), in.Username, in.Password)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Token string     `json:"token"`
		User  store.User `json:"user"`
	}{token, u})
}

func (a *api) logout(w http.ResponseWriter, r *http.Request, _ store.User) error {
	if err := a.store.Logout(r.Context(), bearerToken(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) me(w http.ResponseWriter, _ *http.Request, u store.User) error {
	return writeJSON(w, http.StatusOK, u)
}

type badRequest struct{ message string }

func (e badRequest) Error() string { return e.message }

// errorBody carries a stable code for the client to act on and an English
// message for whoever debugs it.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var bad badRequest
	status, code := http.StatusInternalServerError, "internal"
	switch {
	case errors.As(err, &bad):
		status, code = http.StatusBadRequest, "bad_request"
	case errors.Is(err, store.ErrInvalid):
		status, code = http.StatusUnprocessableEntity, "invalid"
	case errors.Is(err, store.ErrPriceRequired):
		status, code = http.StatusUnprocessableEntity, "price_required"
	case errors.Is(err, store.ErrInsufficientStock):
		status, code = http.StatusConflict, "insufficient_stock"
	case errors.Is(err, store.ErrDuplicate):
		status, code = http.StatusConflict, "duplicate"
	case errors.Is(err, store.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, store.ErrBadCredentials):
		status, code = http.StatusUnauthorized, "bad_credentials"
	}
	message := err.Error()
	if status == http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		message = "internal error"
	}
	writeJSON(w, status, errorBody{code, message})
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so a failed write can only mean that the caller has gone.
	_ = json.NewEncoder(w).Encode(v)
	return nil
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badRequest{"invalid JSON: " + err.Error()}
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, badRequest{"id must be a number"}
	}
	return id, nil
}

func page(r *http.Request) (limit, offset int, err error) {
	limit = defaultLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxLimit {
			return 0, 0, badRequest{"limit must be between 1 and " + strconv.Itoa(maxLimit)}
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if offset, err = strconv.Atoi(v); err != nil || offset < 0 {
			return 0, 0, badRequest{"offset must be 0 or more"}
		}
	}
	return limit, offset, nil
}
