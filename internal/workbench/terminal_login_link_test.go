package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestTerminalLoginLinkUsesGuestPrivateBrowser(t *testing.T) {
	const address = "https://claude.com/cai/oauth/authorize?state=fixture&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback"
	s := testServer(t)
	s.ready = true
	terminal := newTerminalSession(nil)
	terminal.id = "1234567890abcdef"
	s.terminals.sessions = map[string]*terminalSession{terminal.id: terminal}
	finished := make(chan struct{})
	guest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ URL, Login string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Login != terminal.id {
			t.Error("incorrect login request")
		}
		switch r.URL.Path {
		case "/login-open":
			if in.URL != address {
				t.Error("lost authorization parameters")
			}
			_, _ = w.Write([]byte(`{"id":"tab","url":"private"}`))
		case "/login-finish":
			if in.URL != "" {
				t.Error("cleanup exposed URL")
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
			close(finished)
		default:
			t.Error("unexpected browser route")
		}
	}))
	defer guest.Close()
	s.browserControl = localBrowserClient(t, s.lifetimeContext(), guest)
	defer s.browserControl.close()
	w := request(s, "POST", "/api/terminals/"+terminal.id+"/login-link", s.origin, `{"url":"`+address+`"}`, true)
	if w.Code != 200 || w.Body.String() != "{\"id\":\"tab\",\"incognito\":true}\n" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	close(terminal.done)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the terminal retained its login tab")
	}
}

func TestClaudeAuthorizationURL(t *testing.T) {
	for _, valid := range []string{
		"https://claude.ai/oauth/authorize?x=1",
		"https://claude.com/cai/oauth/authorize/?x=1",
	} {
		if !claudeAuthorizationURL(valid) {
			t.Fatalf("rejected %q", valid)
		}
	}
	for _, invalid := range []string{
		"https://example.org/cai/oauth/authorize?x=1",
		"https://claude.com/extra/cai/oauth/authorize?x=1",
		"https://claude.com/cai/oauth/authorize/next?x=1",
		"http://claude.ai/oauth/authorize?x=1",
		"https://claude.ai:90/oauth/authorize?x=1",
		"https://claude.ai@elsewhere.test/oauth/authorize?x=1",
		"https://claude.ai/redirect?x=1",
		"https://claude.ai/oauth/authorize",
	} {
		if claudeAuthorizationURL(invalid) {
			t.Fatalf("accepted %q", invalid)
		}
	}
}

func TestAntigravityAuthorizationURL(t *testing.T) {
	build := func(client, redirect, scheme, host string) string {
		return scheme + "://" + host + "/o/oauth2/auth?access_type=offline&client_id=" + client +
			"&code_challenge=Vc6aUTSlCq27FI0foPb9bX0U-uMed3Z1e7RCE4tX_kg&code_challenge_method=S256" +
			"&prompt=consent&redirect_uri=" + url.QueryEscape(redirect) + "&response_type=code&scope=openid&state=Q"
	}
	valid := build(antigravityOAuthClientID, antigravityOAuthRedirect, "https", "accounts.google.com")
	if !terminalLoginURL(valid) {
		t.Fatalf("rejected %q", valid)
	}
	for _, invalid := range []string{
		build("someone-else.apps.googleusercontent.com", antigravityOAuthRedirect, "https", "accounts.google.com"),
		build(antigravityOAuthClientID, "https://evil.example/cb", "https", "accounts.google.com"),
		build(antigravityOAuthClientID, antigravityOAuthRedirect, "http", "accounts.google.com"),
		build(antigravityOAuthClientID, antigravityOAuthRedirect, "https", "accounts.google.com.evil.test"),
		build(antigravityOAuthClientID, antigravityOAuthRedirect, "https", "accounts.google.com:8443"),
		"https://accounts.google.com/o/oauth2/auth",
		"https://accounts.google.com/oauth2/auth?client_id=" + antigravityOAuthClientID,
	} {
		if terminalLoginURL(invalid) {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
