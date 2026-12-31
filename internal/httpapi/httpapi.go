// Package httpapi serves the register over HTTP as JSON.
package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/clbi/B-tdelsbasen/internal/auth"
	"github.com/clbi/B-tdelsbasen/internal/excel"
	"github.com/clbi/B-tdelsbasen/internal/mail"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

const (
	maxBodyBytes = 1 << 20
	defaultLimit = 50
	maxLimit     = 200
)

type api struct {
	store  *store.Store
	auth   *auth.Auth
	mailer *mail.Mailer
}

// userHandler handles a request from a logged in member of staff.
type userHandler func(w http.ResponseWriter, r *http.Request, u store.User) error

// openHandler handles a request from anyone.
type openHandler func(w http.ResponseWriter, r *http.Request) error

func New(s *store.Store, au *auth.Auth, mailer *mail.Mailer) http.Handler {
	a := &api{s, au, mailer}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)

	mux.HandleFunc("GET /login", servePage("login.html"))
	mux.HandleFunc("GET /register", servePage("register.html"))
	mux.HandleFunc("GET /auth.js", servePage("auth.js"))
	mux.HandleFunc("GET /auth.css", servePage("auth.css"))

	open := func(pattern string, h openHandler) { mux.HandleFunc(pattern, a.withoutUser(h)) }
	open("POST /api/passkeys/register/begin", a.beginRegistration)
	open("POST /api/passkeys/register/finish", a.finishRegistration)
	open("POST /api/passkeys/login/begin", a.beginLogin)
	open("POST /api/passkeys/login/finish", a.finishLogin)
	open("POST /api/sessions", a.startSession)

	staff := func(pattern string, h userHandler) { mux.HandleFunc(pattern, a.requireUser(h)) }

	staff("POST /api/logout", a.logout)
	staff("GET /api/me", a.me)

	staff("GET /api/users", a.listUsers)
	staff("POST /api/users", a.createUser)
	staff("POST /api/users/{id}/invite", a.inviteUser)
	staff("POST /api/users/{id}/reset", a.resetUser)

	staff("GET /api/articles", a.searchArticles)
	staff("POST /api/articles", a.createArticle)
	staff("GET /api/articles/{id}", a.getArticle)
	staff("PUT /api/articles/{id}", a.updateArticle)
	staff("POST /api/articles/{id}/delete", a.deleteArticle)
	staff("POST /api/articles/{id}/restore", a.restoreArticle)
	staff("GET /api/deleted-articles", a.searchDeletedArticles)
	staff("GET /api/articles/{id}/image", a.getImage)
	staff("PUT /api/articles/{id}/image", a.setImage)
	staff("POST /api/articles/{id}/image/delete", a.deleteImage)
	staff("GET /api/articles/{id}/movements", a.movements)
	staff("POST /api/articles/{id}/stock/adjust", a.adjustStock)
	staff("POST /api/articles/{id}/stock/remove", a.removeStock)
	staff("POST /api/articles/{id}/stock/count", a.countStock)
	staff("POST /api/articles/{id}/stock/move", a.moveStock)

	staff("PUT /api/articles/{id}/parts", a.setParts)
	staff("POST /api/articles/{id}/stock/sell-kit", a.sellKit)

	staff("GET /api/locations", a.listLocations)
	staff("POST /api/locations", a.createLocation)
	staff("PUT /api/locations/{id}", a.updateLocation)
	staff("POST /api/locations/{id}/delete", a.deleteLocation)

	staff("GET /api/inquiries", a.listInquiries)
	staff("GET /api/inquiries/count", a.countNewInquiries)
	staff("PUT /api/inquiries/{id}", a.setInquiryStatus)
	staff("POST /api/inquiries/{id}/delete", a.deleteInquiry)

	staff("GET /api/mail", a.mailStatus)
	staff("PUT /api/mail", a.saveMail)
	staff("POST /api/mail/test", a.testMail)

	staff("GET /api/assistants", a.listAssistants)
	staff("POST /api/assistants/{id}/disconnect", a.disconnectAssistant)

	staff("GET /api/statistics", a.statistics)
	staff("GET /api/removals", a.listRemovals)

	staff("GET /api/backup", a.backup)
	staff("POST /api/restore", a.restore)
	staff("GET /api/export", a.export)
	staff("POST /api/import/preview", a.previewImport)
	staff("POST /api/import", a.startImport)
	a.addBrowserVersion(mux)
	a.addCatalogue(mux)
	a.addAssistants(mux)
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
		u, err := a.useSession(w, r, bearerToken(r))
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

func (a *api) withoutUser(h openHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			writeError(w, r, err)
		}
	}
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
	case errors.Is(err, store.ErrBadBackup):
		status, code = http.StatusUnprocessableEntity, "bad_backup"
	case errors.Is(err, store.ErrNewerBackup):
		status, code = http.StatusUnprocessableEntity, "newer_backup"
	case errors.Is(err, excel.ErrUnreadable):
		status, code = http.StatusUnprocessableEntity, "bad_workbook"
	case errors.Is(err, excel.ErrNoNumbers):
		status, code = http.StatusUnprocessableEntity, "no_number_column"
	case errors.Is(err, excel.ErrTooManyRows):
		status, code = http.StatusUnprocessableEntity, "workbook_too_big"
	case errors.Is(err, store.ErrRegisterChanged):
		status, code = http.StatusConflict, "register_changed"
	case errors.Is(err, store.ErrPriceRequired):
		status, code = http.StatusUnprocessableEntity, "price_required"
	case errors.Is(err, store.ErrTooMany):
		status, code = http.StatusTooManyRequests, "too_many"
	case errors.Is(err, mail.ErrNotSetUp):
		status, code = http.StatusConflict, "mail_not_set_up"
	case errors.Is(err, mail.ErrBadAddress):
		status, code = http.StatusUnprocessableEntity, "mail_address"
	case errors.Is(err, mail.ErrKeyRefused):
		status, code = http.StatusUnprocessableEntity, "mail_key_refused"
	case errors.Is(err, mail.ErrMailRefused):
		status, code = http.StatusUnprocessableEntity, "mail_refused"
	case errors.Is(err, mail.ErrUnreachable):
		// Not 502, which a proxy in front may replace with a page of its own.
		status, code = http.StatusServiceUnavailable, "mail_unreachable"
	case errors.Is(err, store.ErrInsufficientStock):
		status, code = http.StatusConflict, "insufficient_stock"
	case errors.Is(err, store.ErrIsKit):
		status, code = http.StatusConflict, "is_kit"
	case errors.Is(err, store.ErrHasStock):
		status, code = http.StatusConflict, "has_stock"
	case errors.Is(err, store.ErrNestedKit):
		status, code = http.StatusConflict, "nested_kit"
	case errors.Is(err, store.ErrInKit):
		status, code = http.StatusConflict, "in_kit"
	case errors.Is(err, store.ErrLocationNotEmpty):
		status, code = http.StatusConflict, "location_not_empty"
	case errors.Is(err, store.ErrLocationTaken):
		status, code = http.StatusConflict, "location_taken"
	case errors.Is(err, store.ErrWrongPicks):
		status, code = http.StatusConflict, "wrong_picks"
	case errors.Is(err, store.ErrDuplicate):
		status, code = http.StatusConflict, "duplicate"
	case errors.Is(err, store.ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, auth.ErrLoginFailed):
		status, code = http.StatusUnauthorized, "login_failed"
	case errors.Is(err, auth.ErrInvalidInvite):
		status, code = http.StatusNotFound, "invalid_invite"
	}
	message := err.Error()
	if strings.HasPrefix(code, "mail_") {
		slog.WarnContext(r.Context(), "mail does not work", "code", code, "error", err)
	}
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

// writeFile sends a whole file that only the caller may keep.
func writeFile(w http.ResponseWriter, contentType string, b *bytes.Buffer) error {
	// A slow connection may need longer than the server gives other answers.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute)); err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(b.Len()))
	h.Set("Cache-Control", "no-store")
	_, _ = b.WriteTo(w) // can only fail if the caller has gone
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
