package workbench

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The guest writes a plain JSON grant on Linux; this is the real shape.
const agyCredentialFixture = `{"token":{"access_token":"ya29.example","token_type":"Bearer",` +
	`"refresh_token":"1//example","expiry":"2026-12-11T02:15:18.058762+09:00","expires_in":3598},` +
	`"auth_method":"consumer","id_token_email":"mcallhiedi@gmail.com"}`

func TestParseAgyCredentialNested(t *testing.T) {
	credential, err := parseAgyCredential([]byte(agyCredentialFixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if credential.AuthMethod != "consumer" || credential.IDTokenEmail != "mcallhiedi@gmail.com" {
		t.Fatalf("account: %+v", credential)
	}
	if credential.Token.AccessToken != "ya29.example" || credential.Token.RefreshToken != "1//example" {
		t.Fatalf("tokens: %+v", credential.Token)
	}
	if credential.Token.Expiry != "2026-12-11T02:15:18.058762+09:00" || credential.Token.TokenType != "Bearer" {
		t.Fatalf("token metadata: %+v", credential.Token)
	}
}

func TestParseAgyCredentialKeyringBase64(t *testing.T) {
	encoded := "go-keyring-base64:" + base64.StdEncoding.EncodeToString([]byte(agyCredentialFixture))
	credential, err := parseAgyCredential([]byte(encoded))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if credential.IDTokenEmail != "mcallhiedi@gmail.com" || credential.Token.AccessToken != "ya29.example" {
		t.Fatalf("credential: %+v", credential)
	}
}

func TestParseAgyCredentialFlatOAuthToken(t *testing.T) {
	flat := `{"access_token":"ya29.flat","tokenType":"Bearer","refreshToken":"1//flat",` +
		`"expires_at":"2027-01-09T14:25:53.699Z","email":"other@example.com"}`
	credential, err := parseAgyCredential([]byte(flat))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if credential.Token.AccessToken != "ya29.flat" || credential.Token.RefreshToken != "1//flat" {
		t.Fatalf("tokens: %+v", credential.Token)
	}
	if credential.Token.Expiry != "2027-01-09T14:25:53.699Z" || credential.IDTokenEmail != "other@example.com" {
		t.Fatalf("metadata: %+v", credential)
	}
}

func TestParseAgyCredentialRejectsUnusablePayloads(t *testing.T) {
	cases := map[string]string{
		"empty":              "   ",
		"garbage":            "not a credential at all",
		"json without token": `{"auth_method":"consumer"}`,
		"empty token":        `{"token":{"access_token":""}}`,
	}
	for name, payload := range cases {
		if _, err := parseAgyCredential([]byte(payload)); err == nil {
			t.Fatalf("%s: expected an error", name)
		}
	}
}

// The export must be exactly the cpa-credential.json shape: three top-level
// keys and four token keys, in this order, so other tools can read it.
func TestAgyCredentialExportShape(t *testing.T) {
	credential, err := parseAgyCredential([]byte(agyCredentialFixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"auth_method":"consumer","id_token_email":"mcallhiedi@gmail.com",` +
		`"token":{"access_token":"ya29.example","refresh_token":"1//example",` +
		`"expiry":"2026-12-11T02:15:18.058762+09:00","token_type":"Bearer"}}`
	if !bytes.Equal(encoded, []byte(want)) {
		t.Fatalf("export shape:\n got %s\nwant %s", encoded, want)
	}
}

func TestAgyCredentialFilename(t *testing.T) {
	credential := agyCredential{IDTokenEmail: "mcallhiedi@gmail.com"}
	if got := agyCredentialFilename(credential, "default"); got != "mcallhiedi@gmail.com-credential.json" {
		t.Fatalf("email filename: %q", got)
	}
	if got := agyCredentialFilename(agyCredential{}, "abc123"); got != "abc123-credential.json" {
		t.Fatalf("id filename: %q", got)
	}
	if got := agyCredentialFilename(agyCredential{IDTokenEmail: "../escape"}, "default"); strings.ContainsAny(got, `/\`) {
		t.Fatalf("path separators survived: %q", got)
	}
}

func TestAgyCredentialScriptSelectsAccountHome(t *testing.T) {
	if script := agyCredentialScript("default"); !strings.Contains(script, `h="$real"`) {
		t.Fatalf("default home missing:\n%s", script)
	}
	script := agyCredentialScript("abc123")
	if !strings.Contains(script, `.local/share/desktop-profiles/abc123/home`) {
		t.Fatalf("profile home missing:\n%s", script)
	}
	if !strings.Contains(script, agyCredentialRelativePath) || !strings.Contains(script, agyCredentialMarker) {
		t.Fatalf("credential path or marker missing:\n%s", script)
	}
	if !strings.Contains(script, agyCredentialMissingMarker) {
		t.Fatalf("missing-file marker absent:\n%s", script)
	}
}

// End-to-end: the handler reads the account's own profile home through the
// guest command and answers with the export shape.
func TestDesktopCLICredentialHandlerReadsProfileHome(t *testing.T) {
	s := testServer(t)
	markTestVMRunning(t, s)
	home := t.TempDir()
	id := strings.Repeat("a", 24)
	list := claudeAccountList{Accounts: []claudeAccount{}, GoogleProfiles: []claudeAccount{{ID: id, Number: 1, Label: "work", DesktopInstanceID: id}}}
	if err := s.saveClaudeAccounts(list); err != nil {
		t.Fatal(err)
	}
	profileHome := filepath.Join(home, ".local/share/desktop-profiles", id, "home")
	tokenDir := filepath.Join(profileHome, ".gemini/antigravity-cli")
	if err := os.MkdirAll(tokenDir, 0700); err != nil {
		t.Fatal(err)
	}
	tokenFile := filepath.Join(tokenDir, "antigravity-oauth-token")
	if err := os.WriteFile(tokenFile, []byte(agyCredentialFixture), 0600); err != nil {
		t.Fatal(err)
	}
	mobileTestSSHRewrite(t, s, home, []string{"HOME=" + home, "PATH=/usr/bin:/bin"}, func(command string) string { return command })

	call := func(target string) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/desktop-instances/"+target+"/cli-credential", nil)
		request.SetPathValue("id", target)
		s.desktopCLICredential(recorder, request)
		var payload map[string]any
		_ = json.Unmarshal(recorder.Body.Bytes(), &payload)
		return recorder, payload
	}

	recorder, payload := call(id)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	if payload["filename"] != "mcallhiedi@gmail.com-credential.json" {
		t.Fatalf("filename: %v", payload["filename"])
	}
	credential, _ := payload["credential"].(map[string]any)
	if credential["auth_method"] != "consumer" || credential["id_token_email"] != "mcallhiedi@gmail.com" {
		t.Fatalf("credential: %v", credential)
	}
	token, _ := credential["token"].(map[string]any)
	if token["access_token"] != "ya29.example" || token["refresh_token"] != "1//example" || token["token_type"] != "Bearer" {
		t.Fatalf("token: %v", token)
	}

	if err := os.Remove(tokenFile); err != nil {
		t.Fatal(err)
	}
	if recorder, _ := call(id); recorder.Code != http.StatusConflict {
		t.Fatalf("missing credential status %d: %s", recorder.Code, recorder.Body.String())
	}
	if recorder, _ := call(strings.Repeat("c", 24)); recorder.Code != http.StatusNotFound {
		t.Fatalf("unknown account status %d", recorder.Code)
	}
}
