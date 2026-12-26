package httpapi

import (
	"embed"
	"encoding/json"
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

//go:embed web
var web embed.FS

func servePage(file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, web, "web/"+file)
	}
}

func (a *api) beginRegistration(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Invite string `json:"invite"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	ceremony, err := a.auth.BeginRegistration(r.Context(), in.Invite)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, ceremony)
}

func (a *api) finishRegistration(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Invite     string          `json:"invite"`
		CeremonyID string          `json:"ceremony_id"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	if err := a.auth.FinishRegistration(r.Context(), in.Invite, in.CeremonyID, in.Credential); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) beginLogin(w http.ResponseWriter, r *http.Request) error {
	ceremony, err := a.auth.BeginLogin(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, ceremony)
}

func (a *api) finishLogin(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		CeremonyID    string          `json:"ceremony_id"`
		Credential    json.RawMessage `json:"credential"`
		CodeChallenge string          `json:"code_challenge"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	code, err := a.auth.FinishLogin(r.Context(), in.CeremonyID, in.Credential, in.CodeChallenge)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]string{"code": code})
}

func (a *api) startSession(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code         string `json:"code"`
		CodeVerifier string `json:"code_verifier"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	token, u, err := a.auth.StartSession(r.Context(), in.Code, in.CodeVerifier)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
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

func (a *api) listUsers(w http.ResponseWriter, r *http.Request, _ store.User) error {
	users, err := a.store.Users(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, users)
}

func (a *api) createUser(w http.ResponseWriter, r *http.Request, _ store.User) error {
	var in struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	u, err := a.store.CreateUser(r.Context(), in.Username, in.Name)
	if err != nil {
		return err
	}
	return a.writeInvite(w, r, http.StatusCreated, u.ID)
}

// inviteUser lets the user add one more device.
func (a *api) inviteUser(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	return a.writeInvite(w, r, http.StatusOK, id)
}

// resetUser is for a lost device: nothing the user had works afterwards.
func (a *api) resetUser(w http.ResponseWriter, r *http.Request, _ store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.store.ResetUser(r.Context(), id); err != nil {
		return err
	}
	return a.writeInvite(w, r, http.StatusOK, id)
}

func (a *api) writeInvite(w http.ResponseWriter, r *http.Request, status int, userID int64) error {
	u, err := a.store.User(r.Context(), userID)
	if err != nil {
		return err
	}
	link, err := a.auth.Invite(r.Context(), userID)
	if err != nil {
		return err
	}
	return writeJSON(w, status, struct {
		User      store.User `json:"user"`
		InviteURL string     `json:"invite_url"`
	}{u, link})
}
