package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/clbi/B-tdelsbasen/internal/assistant"
	"github.com/clbi/B-tdelsbasen/internal/auth"
	"github.com/clbi/B-tdelsbasen/internal/store"
)

const (
	resourceMetadata = "/.well-known/oauth-protected-resource" + auth.MCPPath
	serverMetadata   = "/.well-known/oauth-authorization-server"
	oauthPath        = auth.WebPath + "/oauth"
)

// addAssistants lets AI assistants use the register, see auth/apps.go. All is
// under auth.WebPath except the metadata, which the standards put at the root.
func (a *api) addAssistants(mux *http.ServeMux) {
	mux.HandleFunc("GET "+resourceMetadata, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"resource":                 a.auth.MCPURL(),
			"authorization_servers":    []string{a.auth.Issuer()},
			"bearer_methods_supported": []string{"header"},
			"resource_name":            "Båtdelsbasen",
		})
	})
	mux.HandleFunc("GET "+serverMetadata, func(w http.ResponseWriter, _ *http.Request) {
		base := a.auth.Issuer() + oauthPath
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                a.auth.Issuer(),
			"authorization_endpoint":                base + "/authorize",
			"token_endpoint":                        base + "/token",
			"registration_endpoint":                 base + "/register",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
			// ChatGPT renews its access only if this is here. Every assistant gets to.
			"scopes_supported": []string{"offline_access"},
			"authorization_response_iss_parameter_supported": true,
		})
	})
	mux.HandleFunc("POST "+oauthPath+"/register", registerApp)
	mux.HandleFunc("GET "+oauthPath+"/authorize", a.authorizePage)
	mux.HandleFunc("GET "+oauthPath+"/auth.js", servePage("auth.js"))
	mux.HandleFunc("GET "+oauthPath+"/auth.css", servePage("auth.css"))
	mux.HandleFunc("POST "+oauthPath+"/api/passkeys/login/begin", a.withoutUser(a.beginLogin))
	mux.HandleFunc("POST "+oauthPath+"/api/approve", a.withoutUser(a.approveApp))
	mux.HandleFunc("POST "+oauthPath+"/token", a.appToken)
	mux.Handle(auth.MCPPath, a.requireApp(assistant.Handler(a.store)))
}

// oauthError answers the way RFC 6749 says, which the assistants act on.
func oauthError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]string{"error": code})
}

func registerApp(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RedirectURIs []string `json:"redirect_uris"`
	}
	// Assistants send more than this, so readJSON would refuse it.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&in); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata")
		return
	}
	id, err := auth.AppByRedirects(in.RedirectURIs)
	if err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  id,
		"redirect_uris":              in.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

// authorizePage never sends the user on to an address that isn't an assistant's.
func (a *api) authorizePage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	err := a.auth.CheckAppRequest(auth.AppRequest{
		ClientID: q.Get("client_id"), RedirectURI: q.Get("redirect_uri"), Challenge: q.Get("code_challenge"), Resource: q.Get("resource"),
	})
	if err != nil || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "Länken är inte komplett, eller kommer inte från Claude eller ChatGPT. Börja om därifrån.", http.StatusBadRequest)
		return
	}
	servePage("authorize.html")(w, r)
}

func (a *api) approveApp(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		auth.AppRequest
		CeremonyID string          `json:"ceremony_id"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := readJSON(w, r, &in); err != nil {
		return err
	}
	back, err := a.auth.ApproveApp(r.Context(), in.CeremonyID, in.Credential, in.AppRequest)
	if errors.Is(err, auth.ErrUnknownApp) {
		return badRequest{err.Error()}
	} else if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, map[string]string{"redirect": back})
}

func (a *api) appToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	form := r.PostForm
	if !a.auth.IsOurs(form.Get("resource")) {
		oauthError(w, http.StatusBadRequest, "invalid_target")
		return
	}
	var tokens store.AppTokens
	var err error
	switch form.Get("grant_type") {
	case "authorization_code":
		tokens, err = a.auth.StartApp(r.Context(), form.Get("code"), form.Get("code_verifier"), form.Get("client_id"), form.Get("redirect_uri"))
	case "refresh_token":
		tokens, err = a.store.RenewApp(r.Context(), form.Get("client_id"), form.Get("refresh_token"))
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		oauthError(w, http.StatusBadRequest, "invalid_grant")
		return
	} else if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  tokens.Access,
		"token_type":    "Bearer",
		"expires_in":    int(store.AppAccessLifetime.Seconds()),
		"refresh_token": tokens.Refresh,
	})
}

func (a *api) requireApp(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := a.store.UserByApp(r.Context(), bearerToken(r))
		if errors.Is(err, store.ErrNotFound) {
			challenge := `Bearer resource_metadata="` + a.auth.Issuer() + resourceMetadata + `"`
			if bearerToken(r) != "" {
				challenge += `, error="invalid_token"`
			}
			w.Header().Set("WWW-Authenticate", challenge)
			writeJSON(w, http.StatusUnauthorized, errorBody{"not_logged_in", "connect to the register first"})
			return
		} else if err != nil {
			writeError(w, r, err)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (a *api) listAssistants(w http.ResponseWriter, r *http.Request, u store.User) error {
	connections, err := a.store.AppConnections(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct {
		Address     string                `json:"address"`
		Connections []store.AppConnection `json:"connections"`
	}{a.auth.MCPURL(), connections})
}

func (a *api) disconnectAssistant(w http.ResponseWriter, r *http.Request, u store.User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := a.store.DisconnectApp(r.Context(), u.ID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
