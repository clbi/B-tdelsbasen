package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/clbi/B-tdelsbasen/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const claudeCallback = "https://claude.ai/api/mcp/auth_callback"

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Error   string
}

// approve lets Claude in with anna's passkey and returns the address it leads back to.
func (c *client) approve() *url.URL {
	c.t.Helper()
	in := c.usePasskey(c.device)
	in["client_id"], in["redirect_uri"], in["state"], in["resource"] = "claude", claudeCallback, "a b&c", publicURL+"/stmarin/mcp"
	var out struct{ Redirect string }
	c.do("POST", "/stmarin/oauth/api/approve", in, 200, &out)
	u, err := url.Parse(out.Redirect)
	if err != nil {
		c.t.Fatal(err)
	}
	return u
}

func (c *client) trade(status int, form url.Values) (t tokens) {
	c.t.Helper()
	res, err := http.PostForm(c.url+"/stmarin/oauth/token", form)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	c.wantStatus(res, status)
	if err := json.NewDecoder(res.Body).Decode(&t); err != nil {
		c.t.Fatal(err)
	}
	return t
}

func codeForm(code string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "client_id": {"claude"}, "redirect_uri": {claudeCallback}}
}

func (c *client) connect() tokens {
	c.t.Helper()
	return c.trade(200, codeForm(c.approve().Query().Get("code")))
}

func renewal(refresh string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "client_id": {"claude"}, "refresh_token": {refresh}}
}

func (c *client) mcpStatus(token string) *http.Response {
	c.t.Helper()
	req, _ := http.NewRequest("POST", c.url+"/stmarin/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { res.Body.Close() })
	return res
}

type withToken string

func (t withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(t))
	return http.DefaultTransport.RoundTrip(r)
}

// assistant connects with a real MCP client.
func (c *client) assistant() *mcp.ClientSession {
	c.t.Helper()
	transport := &mcp.StreamableClientTransport{
		Endpoint: c.url + "/stmarin/mcp", HTTPClient: &http.Client{Transport: withToken(c.connect().Access)}, DisableStandaloneSSE: true,
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(c.t.Context(), transport, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { session.Close() })
	return session
}

// call returns the tool's answer as text.
func call(t *testing.T, s *mcp.ClientSession, tool string, in m, wantError bool) string {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError != wantError {
		t.Fatalf("%s: got error %v: %s", tool, res.IsError, text)
	}
	return text
}

func wantText(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("%q is not in %s", p, got)
		}
	}
}

func TestAssistantFindsOutHowToConnect(t *testing.T) {
	c := newClient(t)
	res := c.mcpStatus("")
	c.wantStatus(res, 401)
	_, metadata, _ := strings.Cut(res.Header.Get("WWW-Authenticate"), `resource_metadata="`+publicURL)
	var resource struct {
		Resource string
		Servers  []string `json:"authorization_servers"`
	}
	c.do("GET", strings.TrimSuffix(metadata, `"`), nil, 200, &resource)
	if resource.Resource != publicURL+"/stmarin/mcp" || len(resource.Servers) != 1 || resource.Servers[0] != publicURL {
		t.Fatalf("got %+v", resource)
	}
	var server map[string]any
	c.do("GET", "/.well-known/oauth-authorization-server", nil, 200, &server)
	if server["issuer"] != publicURL || server["token_endpoint"] != publicURL+"/stmarin/oauth/token" {
		t.Fatalf("got %+v", server)
	}
}

func TestOnlyKnownAssistantsCanConnect(t *testing.T) {
	c := newClient(t)
	register := func(want int, uris ...string) (out struct {
		ID string `json:"client_id"`
	}) {
		t.Helper()
		c.do("POST", "/stmarin/oauth/register", m{"client_name": "x", "redirect_uris": uris}, want, &out)
		return out
	}
	if got := register(201, claudeCallback).ID; got != "claude" {
		t.Errorf("got %q", got)
	}
	for _, uri := range []string{"https://chatgpt.com/connector/oauth/a_B-9", "https://chatgpt.com/connector_platform_oauth_redirect"} {
		if got := register(201, uri).ID; got != "chatgpt" {
			t.Errorf("got %q", got)
		}
	}
	register(400)
	register(400, "https://evil.example/callback")
	register(400, claudeCallback, "https://evil.example/callback")
	register(400, "https://chatgpt.com/connector/oauth/a/../../x")

	page := func(want int, change ...string) {
		t.Helper()
		q := url.Values{"response_type": {"code"}, "client_id": {"claude"}, "redirect_uri": {claudeCallback},
			"code_challenge": {challenge(verifier)}, "code_challenge_method": {"S256"}, "resource": {publicURL + "/stmarin/mcp"}}
		for i := 0; i < len(change); i += 2 {
			q.Set(change[i], change[i+1])
		}
		c.wantStatus(c.anyone("GET", "/stmarin/oauth/authorize?"+q.Encode(), nil), want)
	}
	page(200)
	page(400, "client_id", "chatgpt")
	page(400, "redirect_uri", "https://evil.example/")
	page(400, "code_challenge", "")
	page(400, "code_challenge_method", "plain")
	page(400, "resource", "https://evil.example/mcp")

	in := c.usePasskey(c.device)
	in["client_id"], in["redirect_uri"] = "claude", "https://evil.example/"
	c.fails("POST", "/stmarin/oauth/api/approve", in, 400, "bad_request")
}

func TestConnectAssistant(t *testing.T) {
	c := newClient(t)
	back := c.approve()
	q := back.Query()
	if !strings.HasPrefix(back.String(), claudeCallback+"?") || q.Get("state") != "a b&c" || q.Get("iss") != publicURL {
		t.Fatalf("got %s", back)
	}
	// The code is for the assistant only, and only with its verifier.
	c.fails("POST", "/api/sessions", m{"code": q.Get("code"), "code_verifier": verifier}, 401, "login_failed")
	wrong := codeForm(q.Get("code"))
	wrong.Set("code_verifier", "fel")
	if got := c.trade(400, wrong).Error; got != "invalid_grant" {
		t.Fatalf("got %q", got)
	}
	got := c.trade(200, codeForm(q.Get("code")))
	c.trade(400, codeForm(q.Get("code")))
	c.trade(400, codeForm(c.code(c.device))) // a code for the Windows client

	c.wantStatus(c.mcpStatus(got.Access), 200)
	c.wantStatus(c.mcpStatus(c.token), 401)
	staff := *c
	staff.token = got.Access
	staff.fails("GET", "/api/me", nil, 401, "not_logged_in")
}

func TestAssistantRenewsItsAccess(t *testing.T) {
	c := newClient(t)
	first := c.connect()
	second := c.trade(200, renewal(first.Refresh))
	c.wantStatus(c.mcpStatus(first.Access), 401)
	c.wantStatus(c.mcpStatus(second.Access), 200)

	// Repeating it at once is harmless. Later it means that someone has a copy.
	c.trade(400, renewal(first.Refresh))
	c.wantStatus(c.mcpStatus(second.Access), 200)
	if _, err := c.db.Exec(t.Context(), `update app_connections set renewed_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	c.trade(400, renewal(first.Refresh))
	c.wantStatus(c.mcpStatus(second.Access), 401)
	c.trade(400, renewal(second.Refresh))

	third := c.connect()
	if _, err := c.db.Exec(t.Context(), `update app_connections set access_expires_at = now()`); err != nil {
		t.Fatal(err)
	}
	c.wantStatus(c.mcpStatus(third.Access), 401)
	c.trade(200, renewal(third.Refresh))
}

func TestDisconnectAssistant(t *testing.T) {
	c := newClient(t)
	first, second := c.connect(), c.connect()
	var out struct {
		Address     string
		Connections []store.AppConnection
	}
	c.do("GET", "/api/assistants", nil, 200, &out)
	if out.Address != publicURL+"/stmarin/mcp" || len(out.Connections) != 2 || out.Connections[0].App != "claude" {
		t.Fatalf("got %+v", out)
	}
	c.do("POST", "/api/assistants/"+itoa(out.Connections[0].ID)+"/disconnect", nil, 204, nil)
	c.wantStatus(c.mcpStatus(first.Access), 401)
	c.trade(400, renewal(first.Refresh))
	c.wantStatus(c.mcpStatus(second.Access), 200)

	var me struct{ ID int64 }
	c.do("GET", "/api/me", nil, 200, &me)
	if err := c.store.ResetUser(t.Context(), me.ID); err != nil {
		t.Fatal(err)
	}
	c.wantStatus(c.mcpStatus(second.Access), 401)
}

func TestAssistantTools(t *testing.T) {
	c := newClient(t)
	var a article
	c.do("POST", "/api/articles", m{"article_number": "IMP-1", "name": "Impeller", "fits": "Tohatsu 9.8", "price_ore": 34950, "purchase_price_ore": 11111, "visible_on_web": true}, 201, &a)
	other := c.article("IMP-2", "Impeller")
	deleted := c.article("IMP-3", "Impeller")
	c.do("POST", "/api/articles/"+itoa(deleted.ID)+"/delete", nil, 200, nil)
	var l struct{ ID int64 }
	c.do("POST", "/api/locations", m{"code": "A1", "name": "Hyllan"}, 201, &l)
	c.do("POST", "/api/articles/"+itoa(a.ID)+"/stock/adjust", m{"location_id": l.ID, "delta": 4}, 200, nil)
	if err := c.store.CreateInquiry(t.Context(), a.ID, store.InquiryInput{Name: "Örjan Vik", Contact: "070-123 45 67", Message: "Passar den?"}); err != nil {
		t.Fatal(err)
	}
	s := c.assistant()

	listed, err := s.ListTools(t.Context(), nil)
	if err != nil || len(listed.Tools) != 4 {
		t.Fatalf("got %+v, %v", listed, err)
	}
	for _, tool := range listed.Tools {
		if tool.Annotations.ReadOnlyHint != (tool.Name != "save_reply_draft") {
			t.Errorf("%s: got %+v", tool.Name, tool.Annotations)
		}
	}

	found := call(t, s, "search_articles", m{"query": "impeller tohatsu"}, false)
	wantText(t, found, `"article_number":"IMP-1"`, `"price_sek":349.5`, `"quantity":4`, `"more":false`)
	wantText(t, call(t, s, "search_articles", m{"query": "imp", "limit": 1}, false), `"more":true`)
	if all := call(t, s, "search_articles", m{"query": ""}, false); strings.Contains(all, "IMP-3") {
		t.Errorf("a deleted article is in %s", all)
	}
	call(t, s, "search_articles", m{"query": "", "limit": 1000}, true)
	one := call(t, s, "get_article", m{"id": a.ID}, false)
	wantText(t, one, `"locations":[{"code":"A1","name":"Hyllan","quantity":4}]`)
	call(t, s, "get_article", m{"id": deleted.ID}, true)
	wantText(t, call(t, s, "get_article", m{"id": other.ID}, false), `"locations":[]`)

	waiting := call(t, s, "list_new_inquiries", m{}, false)
	wantText(t, waiting, "Passar den?", `"article_id":`+itoa(a.ID))
	for _, text := range []string{found, one, waiting} {
		for _, secret := range []string{"111.11", "11111", "Örjan", "070"} {
			if strings.Contains(text, secret) {
				t.Errorf("%q is in %s", secret, text)
			}
		}
	}

	id := c.inquiries()[0].ID
	call(t, s, "save_reply_draft", m{"inquiry_id": id, "text": "Hej {namn}! Vi har den."}, false)
	var inquiries []store.Inquiry
	c.do("GET", "/api/inquiries", nil, 200, &inquiries)
	if inquiries[0].ReplyDraft != "Hej Örjan Vik! Vi har den." || inquiries[0].Status != "new" {
		t.Fatalf("got %+v", inquiries[0])
	}
	if again := call(t, s, "list_new_inquiries", m{}, false); strings.Contains(again, "Örjan") || !strings.Contains(again, "Hej {namn}!") {
		t.Errorf("got %s", again)
	}
	call(t, s, "save_reply_draft", m{"inquiry_id": id, "text": strings.Repeat("a", 5001)}, true)
	c.do("PUT", "/api/inquiries/"+itoa(id), m{"status": "answered"}, 204, nil)
	call(t, s, "save_reply_draft", m{"inquiry_id": id, "text": "För sent"}, true)
	wantText(t, call(t, s, "list_new_inquiries", m{}, false), `"inquiries":[]`)
}

func TestPublicHostNameReachesTheTools(t *testing.T) {
	c := newClient(t)
	req, _ := http.NewRequest("POST", c.url+"/stmarin/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Host = "register.example.se" // as a proxy on the same computer passes it on
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+c.connect().Access)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("got %s %s", res.Status, body)
	}
}
