//go:build !windows

package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	if payload["filename"] != "default-account@example.test-credential.json" {
		t.Fatalf("filename: %v", payload["filename"])
	}
	credential, _ := payload["credential"].(map[string]any)
	if credential["auth_method"] != "consumer" || credential["id_token_email"] != "default-account@example.test" {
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
