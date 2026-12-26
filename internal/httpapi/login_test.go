package httpapi_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/clbi/B-tdelsbasen/internal/auth"
	"github.com/descope/virtualwebauthn"
)

const (
	publicURL = "https://register.example.se"
	verifier  = "en-hemlighet-som-bara-klienten-har"
)

// device is a computer with one passkey on it.
type device struct {
	rp            virtualwebauthn.RelyingParty
	authenticator virtualwebauthn.Authenticator
	credential    virtualwebauthn.Credential
}

type ceremony struct {
	ID      string
	Options json.RawMessage
}

// publicKey wraps the options the way virtualwebauthn expects them.
func (c ceremony) publicKey() string { return `{"publicKey":` + string(c.Options) + `}` }

func inviteToken(link string) string {
	_, token, _ := strings.Cut(link, "#")
	return token
}

func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func newDevice() *device {
	return &device{
		rp:         virtualwebauthn.RelyingParty{Name: "Båtdelsbasen", ID: "register.example.se", Origin: publicURL},
		credential: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
}

// answerInvite starts a registration and returns the request that finishes it.
func (c *client) answerInvite(d *device, link string) m {
	c.t.Helper()
	var begun ceremony
	c.do("POST", "/api/passkeys/register/begin", m{"invite": inviteToken(link)}, 200, &begun)
	options, err := virtualwebauthn.ParseAttestationOptions(begun.publicKey())
	if err != nil {
		c.t.Fatal(err)
	}
	handle, err := base64.RawURLEncoding.DecodeString(options.UserID)
	if err != nil {
		handle = []byte(options.UserID)
	}
	d.authenticator = virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: handle})
	response := virtualwebauthn.CreateAttestationResponse(d.rp, d.authenticator, d.credential, *options)
	return m{"invite": inviteToken(link), "ceremony_id": begun.ID, "credential": json.RawMessage(response)}
}

func (c *client) register(link string) *device {
	c.t.Helper()
	d := newDevice()
	c.do("POST", "/api/passkeys/register/finish", c.answerInvite(d, link), 204, nil)
	return d
}

// usePasskey starts a login and returns the request that finishes it.
func (c *client) usePasskey(d *device) m {
	c.t.Helper()
	var begun ceremony
	c.do("POST", "/api/passkeys/login/begin", m{}, 200, &begun)
	options, err := virtualwebauthn.ParseAssertionOptions(begun.publicKey())
	if err != nil {
		c.t.Fatal(err)
	}
	response := virtualwebauthn.CreateAssertionResponse(d.rp, d.authenticator, d.credential, *options)
	return m{"ceremony_id": begun.ID, "credential": json.RawMessage(response), "code_challenge": challenge(verifier)}
}

func (c *client) code(d *device) string {
	c.t.Helper()
	var out struct{ Code string }
	c.do("POST", "/api/passkeys/login/finish", c.usePasskey(d), 200, &out)
	return out.Code
}

func (c *client) login(d *device) (token string) {
	c.t.Helper()
	var out struct{ Token string }
	c.do("POST", "/api/sessions", m{"code": c.code(d), "code_verifier": verifier}, 200, &out)
	return out.Token
}

type invited struct {
	User      struct{ ID int64 }
	InviteURL string `json:"invite_url"`
}

func TestLogin(t *testing.T) {
	c := newClient(t)
	var me struct {
		Username, Name string
		Passkeys       int
	}
	c.do("GET", "/api/me", nil, 200, &me)
	if me.Username != "anna" || me.Name != "Anna Ek" || me.Passkeys != 1 {
		t.Fatalf("got %+v", me)
	}
	c.do("POST", "/api/logout", nil, 204, nil)
	c.fails("GET", "/api/me", nil, 401, "not_logged_in")
}

func TestPasskeyAnswerWorksOnce(t *testing.T) {
	c := newClient(t)
	answer := c.usePasskey(c.device)
	c.do("POST", "/api/passkeys/login/finish", answer, 200, nil)
	c.fails("POST", "/api/passkeys/login/finish", answer, 401, "login_failed")
}

func TestPasskeyFromElsewhereIsRefused(t *testing.T) {
	c := newClient(t)
	otherKey := *c.device
	otherKey.credential = virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	c.fails("POST", "/api/passkeys/login/finish", c.usePasskey(&otherKey), 401, "login_failed")

	sameIDOtherKey := otherKey
	sameIDOtherKey.credential.ID = c.device.credential.ID
	c.fails("POST", "/api/passkeys/login/finish", c.usePasskey(&sameIDOtherKey), 401, "login_failed")

	phished := *c.device
	phished.rp.Origin = "https://register.example.com"
	c.fails("POST", "/api/passkeys/login/finish", c.usePasskey(&phished), 401, "login_failed")

	unverified := *c.device
	unverified.authenticator.Options.UserNotVerified = true
	c.fails("POST", "/api/passkeys/login/finish", c.usePasskey(&unverified), 401, "login_failed")
}

func TestCodeNeedsItsVerifierAndWorksOnce(t *testing.T) {
	c := newClient(t)
	c.fails("POST", "/api/sessions", m{"code": c.code(c.device), "code_verifier": "fel"}, 401, "login_failed")

	in := m{"code": c.code(c.device), "code_verifier": verifier}
	c.do("POST", "/api/sessions", in, 200, nil)
	c.fails("POST", "/api/sessions", in, 401, "login_failed")

	answer := c.usePasskey(c.device)
	answer["code_challenge"] = ""
	c.fails("POST", "/api/passkeys/login/finish", answer, 422, "invalid")
}

func TestColleagueIsInvited(t *testing.T) {
	c := newClient(t)
	var bo invited
	c.do("POST", "/api/users", m{"username": "bo", "name": "Bo Alm"}, 201, &bo)
	first := c.answerInvite(newDevice(), bo.InviteURL)
	second := c.answerInvite(newDevice(), bo.InviteURL)
	c.do("POST", "/api/passkeys/register/finish", first, 204, nil)
	c.fails("POST", "/api/passkeys/register/finish", second, 404, "invalid_invite")
	c.fails("POST", "/api/passkeys/register/begin", m{"invite": inviteToken(bo.InviteURL)}, 404, "invalid_invite")
	c.fails("POST", "/api/users", m{"username": "BO", "name": "Bo Alm"}, 409, "duplicate")
}

func TestInviteCannotFinishAnotherUsersRegistration(t *testing.T) {
	c := newClient(t)
	var bo, cia invited
	c.do("POST", "/api/users", m{"username": "bo", "name": "Bo"}, 201, &bo)
	c.do("POST", "/api/users", m{"username": "cia", "name": "Cia"}, 201, &cia)
	answer := c.answerInvite(newDevice(), bo.InviteURL)
	answer["invite"] = inviteToken(cia.InviteURL)
	c.fails("POST", "/api/passkeys/register/finish", answer, 401, "login_failed")
}

func TestNewDeviceKeepsTheOldOne(t *testing.T) {
	c := newClient(t)
	var anna invited
	c.do("POST", "/api/users/1/invite", nil, 200, &anna)
	phone := c.register(anna.InviteURL)
	c.login(phone)
	c.login(c.device)
}

func TestResetShutsOutEverything(t *testing.T) {
	c := newClient(t)
	var bo, unused, reset invited
	c.do("POST", "/api/users", m{"username": "bo", "name": "Bo"}, 201, &bo)
	lost := c.register(bo.InviteURL)
	stolen := &client{t: t, url: c.url, token: c.login(lost)}
	pendingCode := c.code(lost)
	path := "/api/users/" + itoa(bo.User.ID)
	c.do("POST", path+"/invite", nil, 200, &unused)

	c.do("POST", path+"/reset", nil, 200, &reset)

	stolen.fails("GET", "/api/me", nil, 401, "not_logged_in")
	c.fails("POST", "/api/passkeys/login/finish", c.usePasskey(lost), 401, "login_failed")
	c.fails("POST", "/api/sessions", m{"code": pendingCode, "code_verifier": verifier}, 401, "login_failed")
	c.fails("POST", "/api/passkeys/register/begin", m{"invite": inviteToken(unused.InviteURL)}, 404, "invalid_invite")
	c.login(c.register(reset.InviteURL))
	c.do("GET", "/api/me", nil, 200, nil)
	c.fails("POST", "/api/users/999/reset", nil, 404, "not_found")
}

func TestPublicURL(t *testing.T) {
	for publicURL, ok := range map[string]bool{
		"https://register.example.se":      true,
		"http://localhost:8080":            true,
		"http://register.example.se":       false,
		"https://register.example.se/api/": false,
		"register.example.se":              false,
		"":                                 false,
	} {
		if _, err := auth.New(nil, publicURL); (err == nil) != ok {
			t.Errorf("%q: got %v", publicURL, err)
		}
	}
}
