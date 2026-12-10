package workbench

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// The guest writes a plain JSON grant on Linux; this is the real shape.
const agyCredentialFixture = `{"token":{"access_token":"ya29.example","token_type":"Bearer",` +
	`"refresh_token":"1//example","expiry":"2026-12-11T02:15:18.058762+09:00","expires_in":3598},` +
	`"auth_method":"consumer","id_token_email":"default-account@example.test"}`

func TestParseAgyCredentialNested(t *testing.T) {
	credential, err := parseAgyCredential([]byte(agyCredentialFixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if credential.AuthMethod != "consumer" || credential.IDTokenEmail != "default-account@example.test" {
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
	if credential.IDTokenEmail != "default-account@example.test" || credential.Token.AccessToken != "ya29.example" {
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
	want := `{"auth_method":"consumer","id_token_email":"default-account@example.test",` +
		`"token":{"access_token":"ya29.example","refresh_token":"1//example",` +
		`"expiry":"2026-12-11T02:15:18.058762+09:00","token_type":"Bearer"}}`
	if !bytes.Equal(encoded, []byte(want)) {
		t.Fatalf("export shape:\n got %s\nwant %s", encoded, want)
	}
}

func TestAgyCredentialFilename(t *testing.T) {
	credential := agyCredential{IDTokenEmail: "default-account@example.test"}
	if got := agyCredentialFilename(credential, "default"); got != "default-account@example.test-credential.json" {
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
