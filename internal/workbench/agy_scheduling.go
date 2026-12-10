package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type agyScheduling struct {
	Mode    string   `json:"mode"`
	Enabled []string `json:"enabled,omitempty"`
}

func (p agyScheduling) defaults() agyScheduling {
	if p.Mode == "" {
		p.Mode = "balanced"
	}
	return p
}

func newAgyCLIInvocation(args []string) bool {
	if cliGlobal(args) {
		return false
	}
	if _, resume := cliOption(args, "--conversation", "--resume", "-r", "--continue", "-c"); resume {
		return false
	}
	return len(args) == 0 || !slices.Contains([]string{
		"acp", "conversations", "help", "login", "logout", "usage", "agent", "changelog", "models", "mcp", "plugin", "plugins", "mic-serve", "remote-control",
	}, args[0])
}

func (s *Server) updateAgyScheduling(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Mode    string `json:"mode"`
		ID      string `json:"id"`
		Enabled *bool  `json:"enabled"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Mode != "" && (input.Mode != "balanced" && input.Mode != "sequential" || input.ID != "" || input.Enabled != nil) ||
		input.Mode == "" && (!validDesktopInstance(input.ID) || input.Enabled == nil) {
		http.Error(w, "请选择有效的 Antigravity 分配策略或账号", http.StatusBadRequest)
		return
	}
	if err := s.lockCompletion(r.Context()); err != nil {
		requestError(w, err)
		return
	}
	defer s.op.Unlock()
	s.claudeAccounts.mu.Lock()
	defer s.claudeAccounts.mu.Unlock()
	list, err := s.loadClaudeAccounts()
	if err != nil {
		requestError(w, err)
		return
	}
	settings := list.AgyScheduling.defaults()
	if input.Mode != "" {
		settings.Mode = input.Mode
	} else {
		if !slices.ContainsFunc(list.agyEntries(), func(entry desktopEntry) bool { return entry.ID == input.ID }) {
			http.NotFound(w, r)
			return
		}
		settings.Enabled = slices.DeleteFunc(settings.Enabled, func(id string) bool { return id == input.ID })
		if *input.Enabled {
			settings.Enabled = append(settings.Enabled, input.ID)
		}
	}
	list.AgyScheduling = settings
	s.account.mu.Lock()
	if !s.mobileAuthorized(r.Context()) {
		err = errMobileLocked
	} else {
		err = s.saveClaudeAccounts(list)
	}
	s.account.mu.Unlock()
	if err != nil {
		requestError(w, err)
		return
	}
	pin, selected := s.agySelectionStatus(list)
	jsonReply(w, map[string]any{"scheduling": settings, "pinned_id": pin, "selected_id": selected})
}

func (s *Server) agySelectionStatus(list claudeAccountList) (pin, selected string) {
	pin, _ = s.agyPinnedAccount()
	selected = pin
	if selected == "" && len(list.AgyScheduling.Enabled) == 0 {
		selected, _ = s.selectedAgyInstance(list)
	}
	return pin, selected
}

// Caller holds the operation lock through process publication so simultaneous
// starts see one another's account usage.
func (s *Server) selectNewAgyAccount(ctx context.Context, list claudeAccountList) (string, error) {
	pin, err := s.agyPinnedAccount()
	if err != nil {
		return "", err
	}
	if pin != "" {
		return resolveAgyAccount(list, pin)
	}
	settings := list.AgyScheduling.defaults()
	var ids []string
	for _, entry := range list.agyEntries() {
		if slices.Contains(settings.Enabled, entry.ID) {
			ids = append(ids, entry.ID)
		}
	}
	if len(ids) == 0 {
		return s.selectedAgyInstance(list)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	_, states, err := s.desktopCLIStates(ctx, slices.Clone(ids))
	if err != nil {
		return "", errors.New("无法核对参与分配的账号登录状态")
	}
	active, authorizing := s.agySessionLoad()
	now := time.Now()
	var candidates []agyCandidate
	for _, id := range ids {
		if !states[id].SignedIn || authorizing[id] || s.checkCLIAccountUse(agySelection(list, id), false) != nil {
			continue
		}
		data, _ := os.ReadFile(filepath.Join(s.profile, "agy-usage-"+id+".json"))
		remaining := agyHeadroom(data, states[id].Email, now)
		if remaining != 0 {
			candidates = append(candidates, agyCandidate{id, active[id], remaining})
		}
	}
	s.claudeAccounts.mu.Lock()
	last := s.claudeAccounts.agyLastPick
	s.claudeAccounts.mu.Unlock()
	if picked := pickAgyAccount(candidates, settings.Mode, last); picked != "" {
		return picked, nil
	}
	return "", errors.New("没有可自动分配的 Antigravity 账号，请检查账号登录、额度或手动选择账号")
}

func (s *Server) noteAgySelection(id string) {
	s.claudeAccounts.mu.Lock()
	s.claudeAccounts.agyLastPick = id
	s.claudeAccounts.mu.Unlock()
}

func (s *Server) agySessionLoad() (map[string]int, map[string]bool) {
	active, authorizing := map[string]int{}, map[string]bool{}
	s.terminals.mu.Lock()
	for _, session := range s.terminals.sessions {
		if session.kind == "agy" && !session.ended() {
			active[session.physicalProfile]++
		} else if session.kind == "agy-login" && !session.ended() {
			authorizing[session.physicalProfile] = true
		}
	}
	s.terminals.mu.Unlock()
	s.mu.Lock()
	for use := range s.hostCLIUses {
		if use.agy && use.cancel != nil {
			active[use.profile]++
		}
	}
	s.mu.Unlock()
	return active, authorizing
}

type agyCandidate struct {
	id        string
	active    int
	remaining float64
}

func pickAgyAccount(candidates []agyCandidate, mode, last string) string {
	if len(candidates) == 0 {
		return ""
	}
	if mode == "sequential" {
		return candidates[0].id
	}
	start := slices.IndexFunc(candidates, func(c agyCandidate) bool { return c.id == last }) + 1
	best := candidates[start%len(candidates)]
	for i := 1; i < len(candidates); i++ {
		next := candidates[(start+i)%len(candidates)]
		if next.active < best.active || next.active == best.active && next.remaining > best.remaining {
			best = next
		}
	}
	return best.id
}

// A new session has no fixed model group. Skip a profile only when all
// reported groups are known exhausted. -1 represents unavailable readings.
func agyHeadroom(data []byte, email string, now time.Time) float64 {
	var quota struct {
		Email      string `json:"cli_account_email"`
		ObservedAt int64  `json:"observed_at"`
		Groups     []struct {
			Buckets []struct {
				Remaining *float64 `json:"remaining_fraction"`
				Reset     string   `json:"reset_time"`
			} `json:"buckets"`
		} `json:"groups"`
	}
	if json.Unmarshal(data, &quota) != nil || email == "" || quota.Email != email || quota.ObservedAt <= 0 || now.Sub(time.Unix(quota.ObservedAt, 0)) > 15*time.Minute {
		return -1
	}
	best := -1.0
	unknown := false
	for _, group := range quota.Groups {
		remaining := 1.0
		known := len(group.Buckets) > 0
		for _, bucket := range group.Buckets {
			reset, _ := time.Parse(time.RFC3339, bucket.Reset)
			if bucket.Remaining == nil || *bucket.Remaining < 0 || *bucket.Remaining > 1 || !reset.IsZero() && !reset.After(now) {
				known = false
				continue
			}
			remaining = min(remaining, *bucket.Remaining)
		}
		if known || remaining == 0 {
			best = max(best, remaining)
		} else {
			unknown = true
		}
	}
	if best == 0 && unknown {
		return -1
	}
	return best
}
