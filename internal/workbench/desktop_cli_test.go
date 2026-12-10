package workbench

import (
	"context"
	"strings"
	"testing"
)

func TestParseDesktopCLIProbe(t *testing.T) {
	output := "installed\t1\n" +
		"default\tSigned in as default-account@example.test (Google OAuth).\n" +
		"abc123\t\n" +
		"def456\tSigned in as other@example.com (Google OAuth).\n"
	installed, states := parseDesktopCLIProbe([]byte(output))
	if !installed {
		t.Fatal("installed flag lost")
	}
	if got := states["default"]; !got.SignedIn || got.Email != "default-account@example.test" || !got.Available {
		t.Fatalf("default: %+v", got)
	}
	if got := states["abc123"]; got.SignedIn || got.Email != "" || !got.Available {
		t.Fatalf("signed-out profile: %+v", got)
	}
	if got := states["def456"]; !got.SignedIn || got.Email != "other@example.com" {
		t.Fatalf("second profile: %+v", got)
	}
}

func TestParseDesktopCLIProbeWithoutCLI(t *testing.T) {
	installed, states := parseDesktopCLIProbe([]byte("installed\t0\ndefault\t\n"))
	if installed {
		t.Fatal("missing CLI reported as installed")
	}
	if got := states["default"]; got.Available || got.SignedIn {
		t.Fatalf("state without the CLI: %+v", got)
	}
}

func TestSignedInEmail(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"Signed in as default-account@example.test (Google OAuth).", "default-account@example.test"},
		{"Signed in as a@b.c", "a@b.c"},
		{"Error: not signed in; run 'agy login' to sign in", ""},
		{"Signed in as nobody", ""},
		{"", ""},
	} {
		if got := signedInEmail(tc.line); got != tc.want {
			t.Fatalf("signedInEmail(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestDesktopCLIProbeScriptQuotesIDs(t *testing.T) {
	script := desktopCLIProbeScript([]string{"default", "0a1b2c"})
	if !strings.Contains(script, `printf '%s\t%s\n' 0a1b2c "$out"`) {
		t.Fatalf("profile id missing: %s", script)
	}
	if !strings.Contains(script, `"$real/.local/share/desktop-profiles/0a1b2c/home"`) {
		t.Fatalf("profile home missing: %s", script)
	}
	quoted := desktopCLIProbeScript([]string{"a b"})
	if !strings.Contains(quoted, `printf '%s\t%s\n' 'a b' "$out"`) {
		t.Fatalf("unsafe profile id not quoted: %s", quoted)
	}
	if !strings.Contains(script, `HOME="$real" "$bin" login --status`) {
		t.Fatalf("default account does not use the environment home: %s", script)
	}
}

func TestAgyUsageScriptUsesTheAccountHome(t *testing.T) {
	if got := agyUsageScript("default"); !strings.Contains(got, `"$real/.local/bin/agy" usage --json`) || strings.Contains(got, "HOME=") {
		t.Fatalf("default usage must keep the environment home: %s", got)
	}
	got := agyUsageScript("0a1b2c")
	if !strings.Contains(got, `.local/share/desktop-profiles/0a1b2c/home`) || !strings.Contains(got, `usage --json`) {
		t.Fatalf("account usage is not scoped to its home: %s", got)
	}
}

func TestCLIHomeInstanceMapsAccountsToProfiles(t *testing.T) {
	list := claudeAccountList{
		Accounts:       []claudeAccount{{ID: "a1", DesktopInstanceID: "d1"}, {ID: "a2"}},
		GoogleProfiles: []claudeAccount{{ID: "g1"}},
	}
	for _, tc := range []struct{ id, want string }{
		{"a1", "d1"},
		{"a2", "default"},
		{"g1", "g1"},
		{"missing", ""},
	} {
		if got := list.cliHomeInstance(tc.id); got != tc.want {
			t.Fatalf("cliHomeInstance(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestAgySelectorsIncludeGoogleProfilesAndRejectAmbiguousLabels(t *testing.T) {
	first, second := strings.Repeat("a", 24), strings.Repeat("b", 24)
	list := claudeAccountList{Accounts: []claudeAccount{}, GoogleProfiles: []claudeAccount{
		{ID: first, Number: 1, Label: "work", DesktopInstanceID: first},
		{ID: second, Number: 2, Label: "personal", DesktopInstanceID: second},
	}}
	for _, selector := range []string{"1", "#01", first, "work"} {
		got, err := resolveAgyAccount(list, selector)
		if err != nil || got != first {
			t.Fatalf("%q => %q %v", selector, got, err)
		}
	}
	if got, err := resolveAgyAccount(list, "default"); err != nil || got != "default" {
		t.Fatal(got, err)
	}
	list.GoogleProfiles[1].Label = "work"
	if _, err := resolveAgyAccount(list, "work"); err == nil {
		t.Fatal("ambiguous label selected an account")
	}
	list.DefaultDesktopRemoved = true
	if _, err := resolveAgyAccount(list, "default"); err == nil {
		t.Fatal("deleted default still selectable")
	}
}

func TestAgyPinSelectsIndependentHOMEAndFailsWhenDeleted(t *testing.T) {
	s := testServer(t)
	first := strings.Repeat("a", 24)
	list := claudeAccountList{Accounts: []claudeAccount{}, GoogleProfiles: []claudeAccount{{ID: first, Number: 1, Label: "work", DesktopInstanceID: first}}}
	if err := s.saveAgyAccount(context.WithValue(context.Background(), accountEpochKey{}, s.account.epoch), first); err != nil {
		t.Fatal(err)
	}
	if got, err := s.selectedAgyInstance(list); err != nil || got != first {
		t.Fatal(got, err)
	}
	list.GoogleProfiles = nil
	if _, err := s.selectedAgyInstance(list); err == nil {
		t.Fatal("deleted pinned account fell back to default")
	}
}

func TestAgyRoutesResolveGoogleAndDefaultProfiles(t *testing.T) {
	s := testServer(t)
	first, route := strings.Repeat("a", 24), strings.Repeat("b", 24)
	list := claudeAccountList{Accounts: []claudeAccount{}, GoogleProfiles: []claudeAccount{{ID: first, Number: 1, DesktopInstanceID: first}}, DefaultDesktopRoute: &claudeAccount{ID: route, Source: "default", DesktopInstanceID: "default"}}
	if err := s.saveClaudeAccounts(list); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first, route} {
		got, err := s.accountForRoute(id)
		if err != nil || got.ID != id {
			t.Fatal(got, err)
		}
	}
	script := agyHostCommand(first, []string{"-p", "a b; $(touch /tmp/should-not-exist)", "--json"})
	if !strings.Contains(script, `HOME="$h"`) || !strings.Contains(script, first+`/home`) || !strings.Contains(script, `'a b; $(touch /tmp/should-not-exist)'`) {
		t.Fatal(script)
	}
}
