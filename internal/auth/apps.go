package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/clbi/B-tdelsbasen/internal/store"
)

// AI assistants get in with OAuth 2.1: the assistant sends the user to a page
// here, the user approves with a passkey, and the assistant trades the code it
// gets for tokens. Those work for the assistants' tools and nothing else.

// MCPPath is where the assistants' tools are.
const MCPPath = WebPath + "/mcp"

// redirects are the assistants that can be let in, by client id, and where
// each may get its codes. No other address is accepted, so a crafted link can't
// send a code to someone else.
var redirects = map[string]*regexp.Regexp{
	"claude":  regexp.MustCompile(`^https://claude\.(ai|com)/api/mcp/auth_callback$`),
	"chatgpt": regexp.MustCompile(`^https://chatgpt\.com/(connector_platform_oauth_redirect|connector/oauth/[A-Za-z0-9_-]+)$`),
}

// ErrUnknownApp is for an address that is not one of the assistants'.
var ErrUnknownApp = errors.New("only Claude and ChatGPT can be connected")

// AppRequest is what the assistant puts in the address of the approval page.
type AppRequest struct {
	ClientID    string `json:"client_id"`
	RedirectURI string `json:"redirect_uri"`
	Challenge   string `json:"code_challenge"`
	State       string `json:"state"`
	Resource    string `json:"resource"`
}

// Issuer identifies this server to the assistants.
func (a *Auth) Issuer() string { return a.publicURL }

// MCPURL is the address that staff give to the assistant.
func (a *Auth) MCPURL() string { return a.publicURL + MCPPath }

// AppByRedirects returns the client id of the assistant that uses the addresses.
// Every user of an assistant shares it, so there is nothing to store.
func AppByRedirects(uris []string) (clientID string, err error) {
	for id, allowed := range redirects {
		if len(uris) > 0 && !slices.ContainsFunc(uris, func(uri string) bool { return !allowed.MatchString(uri) }) {
			return id, nil
		}
	}
	return "", ErrUnknownApp
}

// IsOurs is true if the assistant asks for access to this register, or doesn't say to what.
func (a *Auth) IsOurs(resource string) bool {
	return resource == "" || strings.TrimSuffix(resource, "/") == a.MCPURL()
}

func (a *Auth) CheckAppRequest(in AppRequest) error {
	allowed, ok := redirects[in.ClientID]
	if !ok || !allowed.MatchString(in.RedirectURI) {
		return ErrUnknownApp
	}
	if !isChallenge(in.Challenge) || !a.IsOurs(in.Resource) {
		return fmt.Errorf("%w: code challenge or resource", store.ErrInvalid)
	}
	return nil
}

// ApproveApp lets the assistant in as the owner of the passkey. It returns the
// address to send the user back to.
func (a *Auth) ApproveApp(ctx context.Context, ceremonyID string, response []byte, in AppRequest) (string, error) {
	if err := a.CheckAppRequest(in); err != nil {
		return "", err
	}
	code, err := a.usePasskey(ctx, ceremonyID, response, "app_code", in)
	if err != nil {
		return "", err
	}
	q := url.Values{"code": {code}, "iss": {a.Issuer()}}
	if in.State != "" {
		q.Set("state", in.State)
	}
	return in.RedirectURI + "?" + q.Encode(), nil
}

// StartApp trades a code from ApproveApp for tokens.
func (a *Auth) StartApp(ctx context.Context, code, verifier, clientID, redirectURI string) (store.AppTokens, error) {
	var data AppRequest
	return a.store.StartApp(ctx, code, clientID, &data, func() bool {
		return data.ClientID == clientID && data.RedirectURI == redirectURI && answers(verifier, data.Challenge)
	})
}
