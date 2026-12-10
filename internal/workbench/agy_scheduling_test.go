package workbench

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAgySchedulingSettingsStayIndependentOfClaude(t *testing.T) {
	s := testServer(t)
	id := strings.Repeat("a", 24)
	list := claudeAccountList{Accounts: []claudeAccount{}, GoogleProfiles: []claudeAccount{{ID: id, DesktopInstanceID: id, Number: 1, Label: "Work"}}}
	if err := s.saveClaudeAccounts(list); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"mode":"sequential"}`, 200},
		{`{"id":"` + id + `","enabled":true}`, 200},
		{`{"id":"` + id + `","enabled":true}`, 200},
		{`{"id":"` + strings.Repeat("b", 24) + `","enabled":true}`, 404},
		{`{"mode":"unknown"}`, 400},
	} {
		w := request(s, "POST", "/api/desktop-instances/cli-scheduling", s.origin, tc.body, true)
		if w.Code != tc.code {
			t.Fatalf("%s: status %d: %s", tc.body, w.Code, w.Body)
		}
	}
	loaded, err := s.loadClaudeAccounts()
	if err != nil || loaded.Scheduling.Mode != "balanced" || loaded.AgyScheduling.Mode != "sequential" ||
		len(loaded.AgyScheduling.Enabled) != 1 || loaded.AgyScheduling.Enabled[0] != id {
		t.Fatalf("unexpected saved preferences: %+v, %v", loaded, err)
	}
}

func TestAgySchedulingBalancesSessionsAndHonorsOrder(t *testing.T) {
	candidates := []agyCandidate{{"a", 2, .9}, {"b", 1, .2}, {"c", 1, .6}}
	if got := pickAgyAccount(candidates, "balanced", ""); got != "c" {
		t.Fatal("balance did not prefer lower load then more quota:", got)
	}
	if got := pickAgyAccount(candidates, "sequential", "a"); got != "a" {
		t.Fatal("sequential did not choose the first available account:", got)
	}
	candidates[2].remaining = candidates[1].remaining
	if got := pickAgyAccount(candidates, "balanced", "b"); got != "c" {
		t.Fatal("equal accounts did not rotate:", got)
	}
}

func TestAgyHeadroomUsesFreshWindowsAcrossModelGroups(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		groups string
		age    time.Duration
		want   float64
	}{
		{`[{"buckets":[{"remaining_fraction":0}]}]`, 0, 0},
		{`[{"buckets":[{"remaining_fraction":0}]}]`, 16 * time.Minute, -1},
		{`[{"buckets":[{"remaining_fraction":0},{"remaining_fraction":0.8}]},{"buckets":[{"remaining_fraction":0.6}]}]`, 0, .6},
		{`[{"buckets":[{"remaining_fraction":0}]},{"buckets":[{}]}]`, 0, -1},
		{fmt.Sprintf(`[{"buckets":[{"remaining_fraction":0,"reset_time":%q}]}]`, now.Add(-time.Minute).Format(time.RFC3339)), 0, -1},
	} {
		data := fmt.Appendf(nil, `{"cli_account_email":"fixture@example.test","observed_at":%d,"groups":%s}`, now.Add(-tc.age).Unix(), tc.groups)
		if got := agyHeadroom(data, "fixture@example.test", now); got != tc.want {
			t.Fatalf("%s: got %v, want %v", data, got, tc.want)
		}
		if got := agyHeadroom(data, "other@example.test", now); got != -1 {
			t.Fatal("a different account inherited the cached quota")
		}
	}
}

func TestAgyAutomaticAllocationOnlyAppliesToNewCLIInvocations(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"-p", "usage"}, true},
		{[]string{"--model", "some-model"}, true},
		{[]string{"--continue"}, false},
		{[]string{"--conversation", "saved"}, false},
		{[]string{"login", "--status"}, false},
		{[]string{"usage", "--json"}, false},
		{[]string{"--help"}, false},
	} {
		if got := newAgyCLIInvocation(tc.args); got != tc.want {
			t.Errorf("%v: got %v, want %v", tc.args, got, tc.want)
		}
	}
}
