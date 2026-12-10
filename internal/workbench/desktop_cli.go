package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"
)

// The Antigravity CLI keeps its credential in $HOME/.gemini, so one home can
// hold both the desktop application and the command-line login. The default
// account keeps the environment's own home; every other account reads the CLI
// state inside its desktop profile.
func desktopCLIHome(id string) string {
	if id == "default" {
		return `"$real"`
	}
	return `"$real/.local/share/desktop-profiles/` + id + `/home"`
}

type desktopCLIState struct {
	SignedIn bool   `json:"signed_in"`
	Email    string `json:"email,omitempty"`
	// Available is false when this environment has no Antigravity CLI.
	Available bool `json:"available"`
}

// One guest call reports every account, so a panel refresh stays a single
// round trip. `agy login --status` only reads the profile's credential file
// and never contacts Google.
const desktopCLIProbe = `real="$HOME"
bin="$real/.local/bin/agy"
if [ -x "$bin" ]; then printf 'installed\t1\n'; else printf 'installed\t0\n'; fi
%s`

func desktopCLIProbeScript(ids []string) string {
	var b strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&b, `if out=$(HOME=%s "$bin" login --status 2>/dev/null); then
  printf '%%s\t%%s\n' %s "$out"
else
  printf '%%s\t\n' %s
fi
`, desktopCLIHome(id), shellescape.Quote(id), shellescape.Quote(id))
	}
	return fmt.Sprintf(desktopCLIProbe, b.String())
}

func parseDesktopCLIProbe(data []byte) (bool, map[string]desktopCLIState) {
	installed := false
	states := map[string]desktopCLIState{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		key, value, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "installed" {
			installed = value == "1"
			continue
		}
		state := desktopCLIState{Available: installed}
		if email := signedInEmail(value); email != "" {
			state.SignedIn, state.Email = true, email
		}
		states[key] = state
	}
	for id, state := range states {
		state.Available = installed
		states[id] = state
	}
	return installed, states
}

// "Signed in as user@example.com (Google OAuth)." is the only line the CLI
// prints for a signed-in profile.
func signedInEmail(status string) string {
	rest, ok := strings.CutPrefix(status, "Signed in as ")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(rest, " \t("); i >= 0 {
		rest = rest[:i]
	}
	if !strings.Contains(rest, "@") {
		return ""
	}
	return rest
}

func (s *Server) desktopCLIStates(ctx context.Context, ids []string) (bool, map[string]desktopCLIState, error) {
	sort.Strings(ids)
	data, err := s.guest(ctx, desktopCLIProbeScript(ids))
	if err != nil {
		return false, nil, err
	}
	installed, states := parseDesktopCLIProbe(data)
	return installed, states, nil
}

// GET /api/desktop-instances/cli: command-line sign-in state per desktop.
func (s *Server) desktopCLIStatus(w http.ResponseWriter, r *http.Request) {
	if !s.accountDesktopsSupported() {
		jsonReply(w, map[string]any{"supported": false, "instances": map[string]desktopCLIState{}})
		return
	}
	if !s.vmRunning() {
		jsonReply(w, map[string]any{"supported": true, "running": false, "instances": map[string]desktopCLIState{}})
		return
	}
	s.claudeAccounts.mu.Lock()
	list, err := s.loadClaudeAccounts()
	s.claudeAccounts.mu.Unlock()
	if err != nil {
		requestError(w, err)
		return
	}
	ids := make([]string, 0, len(list.Accounts)+1)
	if list.hasDefaultDesktop() {
		ids = append(ids, "default")
	}
	for _, a := range list.Accounts {
		if id := a.DesktopInstanceID; id != "" && id != "default" {
			ids = append(ids, id)
		}
	}
	for _, p := range list.GoogleProfiles {
		ids = append(ids, p.ID)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	installed, states, err := s.desktopCLIStates(ctx, ids)
	if err != nil {
		http.Error(w, "无法读取命令行账号状态", 502)
		return
	}
	usage := map[string]json.RawMessage{}
	for _, id := range ids {
		data, err := os.ReadFile(filepath.Join(s.profile, "agy-usage-"+id+".json"))
		if err == nil && json.Valid(data) {
			usage[id] = data
		}
	}
	pin, selected := s.agySelectionStatus(list)
	w.Header().Set("Cache-Control", "no-store")
	jsonReply(w, map[string]any{"supported": true, "running": true, "installed": installed, "instances": states, "usage": usage,
		"selected_id": selected, "pinned_id": pin, "scheduling": list.AgyScheduling.defaults()})
}

// agyUsageScript asks the CLI for the account's own quota. The CLI reads the
// credential from $HOME, so the profile home selects the account.
func agyUsageScript(id string) string {
	home := desktopCLIHome(id)
	if id == "default" {
		return `exec "$real/.local/bin/agy" usage --json`
	}
	return `HOME=` + home + ` exec "$real/.local/bin/agy" usage --json`
}

// GET /api/desktop-instances/{id}/cli-usage: the account's own quota. This
// reaches Google, so the panel asks for it on demand instead of on load.
func (s *Server) desktopCLIUsage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validDesktopInstance(id) {
		http.NotFound(w, r)
		return
	}
	if !s.vmRunning() || s.busy() {
		http.Error(w, "请先启动环境", http.StatusConflict)
		return
	}
	if !s.op.TryLock() {
		http.Error(w, "另一个操作仍在进行，请稍候", 409)
		return
	}
	defer s.op.Unlock()
	data, err := s.readDesktopCLIUsage(r.Context(), id)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) readDesktopCLIUsage(parent context.Context, id string) (json.RawMessage, error) {
	if !s.accountDesktopsSupported() || !s.vmRunning() {
		return nil, errors.New("请先启动环境")
	}
	list, err := s.cliAccountRoster()
	if err != nil {
		return nil, err
	}
	if !validDesktopInstance(id) || !list.hasDesktop(id) {
		return nil, os.ErrNotExist
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	probeCtx, stopProbe := context.WithTimeout(ctx, 5*time.Second)
	_, states, _ := s.desktopCLIStates(probeCtx, []string{id})
	stopProbe()
	script := `real="$HOME"
` + agyUsageScript(id)
	if owner := list.desktopRouteAccount(id); owner != nil {
		script, err = s.routeAccountCommand(ctx, owner.ID, script)
		if err != nil {
			return nil, err
		}
	}
	data, err := s.guest(ctx, script)
	if err != nil {
		return nil, errors.New("无法读取额度，请检查该账号的 CLI 登录状态和代理")
	}
	var payload struct {
		Status  string `json:"status"`
		Command struct {
			Data json.RawMessage `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(data, &payload) != nil || payload.Status != "SUCCESS" {
		return nil, errors.New("额度数据无法解析，请重新登录该账号后重试")
	}
	var result map[string]any
	if json.Unmarshal(payload.Command.Data, &result) != nil || result == nil {
		return nil, errors.New("额度数据无法解析")
	}
	result["observed_at"] = time.Now().Unix()
	// The scheduler must not apply a previous login's quota to the same HOME.
	result["cli_account_email"] = states[id].Email
	err = writePrivate(filepath.Join(s.profile, "agy-usage-"+id+".json"), result)
	delete(result, "cli_account_email")
	if err != nil {
		return nil, err
	}
	return json.Marshal(result)
}

func (s *Server) desktopCLIDefault(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !readJSON(w, r, &input) {
		return
	}
	list, err := s.cliAccountRoster()
	if err != nil {
		requestError(w, err)
		return
	}
	id := r.PathValue("id")
	if id == "auto" {
		id = ""
	} else if !list.hasDesktop(id) {
		http.NotFound(w, r)
		return
	}
	if err := s.saveAgyAccount(r.Context(), id); err != nil {
		requestError(w, err)
		return
	}
	pin, selected := s.agySelectionStatus(list)
	jsonReply(w, map[string]string{"selected_id": selected, "pinned_id": pin})
}

// cliHomeInstance maps a CLI account to the desktop instance whose profile
// home holds its credential. Google profiles are their own instance.
func (list claudeAccountList) cliHomeInstance(id string) string {
	for _, p := range list.GoogleProfiles {
		if p.ID == id {
			return p.ID
		}
	}
	for _, a := range list.Accounts {
		if a.ID != id {
			continue
		}
		if a.DesktopInstanceID != "" {
			return a.DesktopInstanceID
		}
		return "default"
	}
	return ""
}
