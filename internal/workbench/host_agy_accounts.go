package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"al.essio.dev/pkg/shellescape"
	"github.com/sylvinus/agent-vm/internal/cagecmd"
)

// Antigravity uses the Desktop registry and HOME, never Claude's OAuth status.
func (list claudeAccountList) desktopRouteAccount(instance string) *claudeAccount {
	if a := list.desktopOwner(instance); a != nil {
		return a
	}
	if instance == "default" {
		return list.DefaultDesktopRoute
	}
	return nil
}

func (list claudeAccountList) agyEntries() []desktopEntry {
	var entries []desktopEntry
	if list.hasDefaultDesktop() {
		entries = append(entries, list.desktopEntry("default"))
	}
	for _, a := range list.Accounts {
		if a.DesktopInstanceID != "" && a.DesktopInstanceID != "default" {
			entries = append(entries, list.desktopEntry(a.DesktopInstanceID))
		}
	}
	for _, a := range list.GoogleProfiles {
		entries = append(entries, list.desktopEntry(a.ID))
	}
	return entries
}

func resolveAgyAccount(list claudeAccountList, selector string) (string, error) {
	selector = strings.TrimSpace(selector)
	number, numberErr := strconv.ParseUint(strings.TrimPrefix(selector, "#"), 10, 32)
	var match string
	for _, entry := range list.agyEntries() {
		owner := list.desktopOwner(entry.ID)
		name, email := "", ""
		if owner != nil {
			name, email = owner.Name, owner.Email
		}
		if selector == "" || !(entry.ID == selector || entry.AccountID != "" && entry.AccountID == selector || entry.Number > 0 && numberErr == nil && uint64(entry.Number) == number || entry.Label == selector || name != "" && strings.EqualFold(name, selector) || email != "" && strings.EqualFold(email, selector)) {
			continue
		}
		if match != "" && match != entry.ID {
			return "", errors.New("有多个同名账号，请使用 cage account list 中的编号或 ID")
		}
		match = entry.ID
	}
	if match == "" {
		return "", errors.New("找不到该 Antigravity 账号，请运行 cage account list")
	}
	return match, nil
}

func (s *Server) agyAccountManagement(list claudeAccountList) bool {
	s.mu.Lock()
	agy := claudeTerminalCommand(s.preferences) != "claude"
	s.mu.Unlock()
	return agy && (len(list.GoogleProfiles) > 0 || len(list.Accounts) == 0)
}

func (s *Server) agyPinnedAccount() (string, error) {
	data, err := os.ReadFile(filepath.Join(s.profile, "host-agy-account.json"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var record struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(data, &record) != nil || record.ID != "" && !validDesktopInstance(record.ID) {
		return "", errors.New("CLI 账号设置无效，请运行 cage agy account use auto")
	}
	return record.ID, nil
}

func (s *Server) saveAgyAccount(ctx context.Context, instance string) error {
	s.account.mu.Lock()
	defer s.account.mu.Unlock()
	if !s.mobileAuthorized(ctx) {
		return errMobileLocked
	}
	return writePrivate(filepath.Join(s.profile, "host-agy-account.json"), map[string]string{"id": instance})
}

func (s *Server) selectedAgyInstance(list claudeAccountList) (string, error) {
	pin, err := s.agyPinnedAccount()
	if err != nil {
		return "", err
	}
	if pin != "" {
		return resolveAgyAccount(list, pin)
	}
	if list.hasDefaultDesktop() {
		return "default", nil
	}
	entries := list.agyEntries()
	if len(entries) == 1 {
		return entries[0].ID, nil
	}
	return "", errors.New("请运行 cage account use <账号编号> 选择 Antigravity 账号")
}

func agySelection(list claudeAccountList, instance string) claudeSelection {
	selection := claudeSelection{GuestID: instance}
	if owner := list.desktopRouteAccount(instance); owner != nil {
		selection.ID = owner.ID
	}
	return selection
}

// One-shot host commands change only the next invocation. Existing sessions
// keep their original HOME and network until they exit.
func (s *Server) cliAgyAccountCommand(ctx context.Context, c *hostCLIConn, in hostCLIRequest) error {
	list, err := s.cliAccountRoster()
	if err != nil {
		return err
	}
	action := strings.TrimPrefix(in.Action, "agy-")
	if action == "resolve-name" {
		instance, err := resolveAgyAccount(list, in.Name)
		if err != nil {
			return err
		}
		if _, err = io.WriteString(hostCLIOutput{c, 'o'}, instance); err != nil {
			return err
		}
		return c.event(hostCLIEvent{Type: "exit"})
	}
	if action == "use-account" {
		instance := ""
		if in.Account != "auto" {
			instance, err = resolveAgyAccount(list, in.Account)
			if err != nil {
				return err
			}
		}
		if err = s.saveAgyAccount(ctx, instance); err != nil {
			return err
		}
		if instance == "" {
			return c.event(hostCLIEvent{Type: "exit", Message: "已取消固定的 Antigravity 账号，新会话按当前分配策略启动。"})
		}
		return c.event(hostCLIEvent{Type: "exit", Message: "Antigravity CLI 默认账号已保存；新任务使用该账号及其代理。"})
	}
	if action == "usage-account" || action == "proxy-account" {
		instance := ""
		if in.Account == "" {
			instance, err = s.selectedAgyInstance(list)
		} else {
			instance, err = resolveAgyAccount(list, in.Account)
		}
		if err != nil {
			return err
		}
		if action == "usage-account" {
			s.op.Lock()
			defer s.op.Unlock()
			data, err := s.readDesktopCLIUsage(ctx, instance)
			if err != nil {
				return err
			}
			if _, err = (hostCLIOutput{c, 'o'}).Write(append(data, '\n')); err != nil {
				return err
			}
		} else {
			s.op.Lock()
			defer s.op.Unlock()
			s.claudeAccounts.mu.Lock()
			defer s.claudeAccounts.mu.Unlock()
			list, err = s.loadClaudeAccounts()
			if err != nil {
				return err
			}
			if !list.hasDesktop(instance) {
				return os.ErrNotExist
			}
			owner := list.desktopRouteAccount(instance)
			if owner == nil && instance == "default" {
				list.DefaultDesktopRoute = &claudeAccount{ID: randomToken()[:24], Source: "default", DesktopInstanceID: "default"}
				owner = list.DefaultDesktopRoute
			}
			if owner == nil {
				return os.ErrNotExist
			}
			node := in.Name
			if node == "auto" {
				node = ""
			}
			if err = s.checkCLIAccountUse(agySelection(list, instance), true); err != nil {
				return err
			}
			if err = s.setDesktopNode(owner, node); err != nil {
				return err
			}
			s.account.mu.Lock()
			if s.mobileAuthorized(ctx) {
				err = s.saveClaudeAccounts(list)
			} else {
				err = errMobileLocked
			}
			s.account.mu.Unlock()
			if err != nil {
				return err
			}
		}
		return c.event(hostCLIEvent{Type: "exit"})
	}
	if action == "rename-account" {
		instance, err := resolveAgyAccount(list, in.Account)
		if err != nil {
			return err
		}
		if !cagecmd.ValidAccountName(in.Name) {
			return errors.New("请输入有效的账号命令名")
		}
		s.op.Lock()
		defer s.op.Unlock()
		s.claudeAccounts.mu.Lock()
		defer s.claudeAccounts.mu.Unlock()
		list, err = s.loadClaudeAccounts()
		if err != nil {
			return err
		}
		for _, e := range list.agyEntries() {
			if e.ID != instance && strings.EqualFold(e.Label, in.Name) {
				return errors.New("该账号名称已被使用")
			}
		}
		if _, err = list.renameDesktop(instance, in.Name); err != nil {
			return err
		}
		s.account.mu.Lock()
		if s.mobileAuthorized(ctx) {
			err = s.saveClaudeAccounts(list)
		} else {
			err = errMobileLocked
		}
		s.account.mu.Unlock()
		if err != nil {
			return err
		}
		return c.event(hostCLIEvent{Type: "exit", Message: "账号名称已保存。"})
	}
	_, selectedID := s.agySelectionStatus(list)
	var b strings.Builder
	if action == "account-status" {
		fmt.Fprintf(&b, "已登记 Antigravity 账号：%d\n", len(list.agyEntries()))
	} else {
		table := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "#\tID\tNAME\tPROXY\tCLI")
		for _, e := range list.agyEntries() {
			number := "—"
			if e.Number > 0 {
				number = "#" + strconv.FormatUint(uint64(e.Number), 10)
			}
			proxy, selected := e.ProxyNodeID, ""
			if proxy == "" {
				proxy = "环境出口"
			}
			if e.ID == selectedID {
				selected = "[CLI]"
			}
			if slices.Contains(list.AgyScheduling.Enabled, e.ID) {
				selected = strings.TrimSpace(selected + " [调度]")
			}
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", number, e.ID, e.Label, proxy, selected)
		}
		_ = table.Flush()
	}
	if _, err := io.WriteString(hostCLIOutput{c, 'o'}, b.String()); err != nil {
		return err
	}
	return c.event(hostCLIEvent{Type: "exit"})
}

// HOME is applied at exec, after shell startup and binary resolution.
func agyHostCommand(instance string, args []string) string {
	return `{ real="$HOME"; h=` + desktopCLIHome(instance) + `; mkdir -p "$h" && exec env HOME="$h" PATH="$real/.local/bin:$PATH" "$real/.local/bin/agy"` + " " + shellescape.QuoteCommand(args) + `; }`
}
