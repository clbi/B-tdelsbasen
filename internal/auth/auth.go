// Package auth logs staff in with passkeys.
//
// A passkey belongs to a web domain, so the Windows client can't use one
// itself. It opens the login page in the browser and gets a code back on
// 127.0.0.1, which it trades for a session. PKCE (RFC 7636) makes the code
// useless to any other program that sees it.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

// WebPath is where the browser version of the register is.
const WebPath = "/stmarin"

const (
	inviteLifetime   = 24 * time.Hour
	ceremonyLifetime = 5 * time.Minute
	codeLifetime     = time.Minute
)

var (
	ErrLoginFailed   = errors.New("the passkey was not accepted")
	ErrInvalidInvite = errors.New("the link has been used or has expired")
)

type Auth struct {
	store     *store.Store
	webauthn  *webauthn.WebAuthn
	publicURL string
	domain    string
}

// New takes the address that staff reach the API on, such as
// https://register.example.se. Passkeys stop working if its domain changes.
func New(s *store.Store, publicURL string) (*Auth, error) {
	u, err := url.Parse(publicURL)
	if err != nil {
		return nil, fmt.Errorf("public URL: %w", err)
	}
	domain := u.Hostname()
	if domain == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, fmt.Errorf("public URL %q must be a scheme and a host only", publicURL)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && domain == "localhost") {
		return nil, fmt.Errorf("public URL %q must use https, which passkeys require", publicURL)
	}
	w, err := webauthn.New(&webauthn.Config{
		RPID:          domain,
		RPDisplayName: "Båtdelsbasen",
		RPOrigins:     []string{publicURL},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, err
	}
	return &Auth{s, w, publicURL, domain}, nil
}

// HTTPS is false only for development on localhost.
func (a *Auth) HTTPS() bool { return strings.HasPrefix(a.publicURL, "https:") }

// Invite returns a link where the user can add a passkey. It works once.
func (a *Auth) Invite(ctx context.Context, userID int64) (string, error) {
	token, err := a.store.CreateToken(ctx, "invite", &userID, nil, inviteLifetime)
	if err != nil {
		return "", err
	}
	// After the #, so that the token isn't sent to the server and logged on the way.
	return a.publicURL + WebPath + "/register#" + token, nil
}

// Ceremony is what the browser needs to use or create a passkey. ID goes back
// with the result.
type Ceremony struct {
	ID      string `json:"id"`
	Options any    `json:"options"`
}

func (a *Auth) BeginRegistration(ctx context.Context, invite string) (Ceremony, error) {
	u, err := a.invitedUser(ctx, invite)
	if err != nil {
		return Ceremony{}, err
	}
	existing := webauthn.Credentials(u.credentials).CredentialDescriptors()
	creation, session, err := a.webauthn.BeginRegistration(u, webauthn.WithExclusions(existing))
	if err != nil {
		return Ceremony{}, err
	}
	id, err := a.store.CreateToken(ctx, "registration", &u.ID, session, ceremonyLifetime)
	return Ceremony{id, creation.Response}, err
}

func (a *Auth) FinishRegistration(ctx context.Context, invite, ceremonyID string, response []byte) error {
	u, err := a.invitedUser(ctx, invite)
	if err != nil {
		return err
	}
	session, err := a.takeCeremony(ctx, "registration", ceremonyID)
	if err != nil {
		return err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return rejected(ctx, err)
	}
	credential, err := a.webauthn.CreateCredential(u, session, parsed)
	if err != nil {
		return rejected(ctx, err)
	}
	err = a.store.AddPasskey(ctx, invite, u.ID, a.domain, credential.ID, credential)
	if errors.Is(err, store.ErrNotFound) {
		return ErrInvalidInvite
	}
	return err
}

func (a *Auth) BeginLogin(ctx context.Context) (Ceremony, error) {
	assertion, session, err := a.webauthn.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return Ceremony{}, err
	}
	id, err := a.store.CreateToken(ctx, "login", nil, session, ceremonyLifetime)
	return Ceremony{id, assertion.Response}, err
}

type codeData struct {
	Challenge string `json:"challenge"`
}

// FinishLogin returns a code for the program that started the login.
// codeChallenge is the PKCE S256 challenge that program made.
func (a *Auth) FinishLogin(ctx context.Context, ceremonyID string, response []byte, codeChallenge string) (code string, err error) {
	if !isChallenge(codeChallenge) {
		return "", fmt.Errorf("%w: code challenge", store.ErrInvalid)
	}
	return a.usePasskey(ctx, ceremonyID, response, "code", codeData{codeChallenge})
}

// usePasskey checks the passkey's answer and returns a code of the given kind.
func (a *Auth) usePasskey(ctx context.Context, ceremonyID string, response []byte, codeKind string, data any) (code string, err error) {
	session, err := a.takeCeremony(ctx, "login", ceremonyID)
	if err != nil {
		return "", err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return "", rejected(ctx, err)
	}
	var found *user
	_, credential, err := a.webauthn.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		if len(handle) != 16 {
			return nil, store.ErrNotFound
		}
		u, err := a.store.UserByHandle(ctx, [16]byte(handle))
		if err != nil {
			return nil, err
		}
		found, err = a.withCredentials(ctx, u)
		return found, err
	}, session, parsed)
	if err != nil {
		return "", rejected(ctx, err)
	}
	if credential.Authenticator.CloneWarning {
		return "", rejected(ctx, errors.New("the passkey's counter went backwards, so it may have been copied"))
	}
	code, err = a.store.UsePasskey(ctx, found.ID, credential.ID, credential, codeKind, data, codeLifetime)
	if errors.Is(err, store.ErrNotFound) {
		return "", ErrLoginFailed
	}
	return code, err
}

// StartSession trades a code from FinishLogin for a session token.
func (a *Auth) StartSession(ctx context.Context, code, verifier string) (token string, u store.User, err error) {
	var data codeData
	token, u, err = a.store.StartSession(ctx, code, &data, func() bool { return answers(verifier, data.Challenge) })
	if errors.Is(err, store.ErrNotFound) {
		err = ErrLoginFailed
	}
	return token, u, err
}

func isChallenge(s string) bool {
	sum, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && len(sum) == sha256.Size
}

// answers is true if the PKCE challenge was made from the verifier.
func answers(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

// Login is for the browser version, which uses the passkey itself and needs no
// code: it goes from the passkey's answer to a session token in one step.
func (a *Auth) Login(ctx context.Context, ceremonyID string, response []byte) (token string, err error) {
	verifier := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	code, err := a.FinishLogin(ctx, ceremonyID, response, base64.RawURLEncoding.EncodeToString(sum[:]))
	if err != nil {
		return "", err
	}
	token, _, err = a.StartSession(ctx, code, verifier)
	return token, err
}

// takeCeremony makes every challenge work once, whether or not the attempt succeeds.
func (a *Auth) takeCeremony(ctx context.Context, kind, id string) (session webauthn.SessionData, err error) {
	err = a.store.TakeToken(ctx, kind, id, &session)
	if errors.Is(err, store.ErrNotFound) {
		err = ErrLoginFailed
	}
	return session, err
}

// rejected logs why a passkey was refused and hides it from the caller.
func rejected(ctx context.Context, err error) error {
	details := ""
	if e, ok := errors.AsType[*protocol.Error](err); ok {
		details = e.DevInfo
	}
	slog.WarnContext(ctx, "passkey refused", "error", err, "details", details)
	return ErrLoginFailed
}

func (a *Auth) invitedUser(ctx context.Context, invite string) (*user, error) {
	u, err := a.store.UserByInvite(ctx, invite)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrInvalidInvite
	} else if err != nil {
		return nil, err
	}
	return a.withCredentials(ctx, u)
}

func (a *Auth) withCredentials(ctx context.Context, u store.User) (*user, error) {
	raw, err := a.store.Passkeys(ctx, u.ID, a.domain)
	if err != nil {
		return nil, err
	}
	credentials := make([]webauthn.Credential, len(raw))
	for i := range raw {
		if err := json.Unmarshal(raw[i], &credentials[i]); err != nil {
			return nil, err
		}
	}
	return &user{u, credentials}, nil
}

type user struct {
	store.User
	credentials []webauthn.Credential
}

func (u *user) WebAuthnID() []byte                         { return u.Handle[:] }
func (u *user) WebAuthnName() string                       { return u.Username }
func (u *user) WebAuthnDisplayName() string                { return u.Name }
func (u *user) WebAuthnCredentials() []webauthn.Credential { return u.credentials }
