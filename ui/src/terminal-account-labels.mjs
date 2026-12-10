import { translate } from "./message-catalog.mjs";

// Antigravity identities live in the Desktop registry. The older field name
// on a terminal does not determine which provider owns its account.
export function terminalAccountPresentation(tab, claudeAccounts = [], desktopInstances = [], tr = translate) {
  const kind = tab?.terminalKind || tab?.kind;
  const antigravity = kind === "agy" || kind === "agy-login";
  const id = tab?.claude_account_id;
  let account;
  if (antigravity) {
    account = desktopInstances.find(row => row.id === id || row.account_id && row.account_id === id);
    if (!account && (!id || tab.claude_account_source === "default")) {
      account = desktopInstances.find(row => row.id === "default");
    }
  } else {
    account = claudeAccounts.find(row => row.id === id);
  }
  const label = account?.label || account?.email || (antigravity ? tr("Antigravity 账号")
    : kind === "claude-login" ? tr("新账号登录") : id ? tr("Claude 账号") : "");
  let title = tab?.title;
  // Existing sessions retain the titles assigned by the previous backend.
  if (antigravity && title === "Agy 账号登录") title = tr("Antigravity 账号登录");
  else if (antigravity && /^Agy \d+$/.test(title)) title = title.replace(/^Agy /, "Antigravity ");
  const detail = antigravity ? `Antigravity · ${label}`
    : kind === "claude-login" ? tr("登录 · {0}", label || tr("新账号"))
    : label ? tab.claude_account_source === "default" ? tr("Claude · {0}（启动时账号）", label) : `Claude · ${label}` : "";
  return { antigravity, label, number: account?.number, title, detail };
}
