import React, {useCallback, useEffect, useRef, useState} from "react";
import {Check, Clock3, Download, Globe2, Monitor, Pencil, Plus, RefreshCw, SlidersHorizontal, Terminal, Trash2} from "lucide-react";
import {InlineSelect} from "./inline-select";
import {api, native, nativeAvailable} from "./api";
import {useTranslation} from "./interface-language.mjs";
import logo from "./logo.png";
import {quotaGroups, quotaResetLabel} from "./antigravity-quota.mjs";
import "./claude-accounts.css";

// Ordinary reads never start an upstream usage query.
export function useClaudeAccounts() {
  const [registry, setRegistry] = useState(null);
  const [error, setError] = useState("");
  const generation = useRef(0);
  const pendingMutation = useRef(0);
  const polling = useRef(false);
  const load = useCallback(async (change, visiblePanel = false) => {
    if (!change && (pendingMutation.current || (visiblePanel && polling.current))) return;
    const request = ++generation.current;
    if (change) pendingMutation.current++;
    else if (visiblePanel) polling.current = true;
    try {
      const value = await api(visiblePanel ? "/claude-accounts?panel=visible" : "/claude-accounts", change);
      if (!Array.isArray(value?.accounts)) throw new Error("无法读取 Claude 账号列表");
      if (generation.current === request) {
        setRegistry(value);
        setError("");
      }
      return value.accounts;
    } catch (e) {
      if (generation.current === request) setError(e.message);
      if (change) throw e;
    } finally {
      if (change) pendingMutation.current--;
      else if (visiblePanel) polling.current = false;
    }
  }, []);
  useEffect(() => { load(); return () => { generation.current++; }; }, [load]);
  return { accounts: registry?.accounts ?? null, detected: registry?.detected,
    detectionStatus: registry?.detection_status, detectionError: registry?.detection_error,
    usageRunning: registry?.usage_panel_running, usageUnavailable: registry?.usage_unavailable_reason,
    scheduling: registry?.scheduling || {mode:"balanced",switch_policy:"ask"}, loginNotice: registry?.login_notice, error, load };
}

function AccountProxySelect({ sources, value, disabled, onChange, label }) {
  const tr = useTranslation();
  const nodes = sources.flatMap(source => source.nodes || []);
  return <InlineSelect aria-label={label || tr("账号出口")} value={value || ""} disabled={disabled} onValueChange={onChange}>
    <option value="">{tr("跟随环境出口")}</option>
    {!!value && !nodes.some(n => n.id === value) && <option value={value} disabled>{tr("节点已不可用")}</option>}
    {sources.map(source => <optgroup key={source.id} label={source.name}>
      {(source.nodes || []).map(n => <option key={n.id} value={n.id} disabled={!!n.blocked_reason}>{n.name}</option>)}
    </optgroup>)}
  </InlineSelect>;
}

function AccountQuota({ payload, now, loading }) {
  const tr = useTranslation();
  const groups = quotaGroups(payload);
  const observed = Number.isFinite(payload?.observed_at) && payload.observed_at > 0 ? payload.observed_at * 1000 : null;
  const stale = observed && now - observed > 15 * 60 * 1000;
  return <div className="agy-quota" aria-busy={loading}>
    {!groups.length ? <div className="agy-quota-empty"><span className="agy-empty-track"/>
      <span>{loading ? tr("正在查询账号额度…") : payload ? tr("该账号暂未返回模型额度") : tr("尚未读取额度")}</span>
    </div> : groups.map((group, index) => <section className="agy-quota-group" key={`${group.name}-${index}`} aria-label={group.name}>
      <div className="agy-quota-group-title"><strong>{group.name}</strong><span>{tr("剩余额度")}</span></div>
      {group.buckets.map(bucket => {
        const expired = bucket.reset !== null && bucket.reset <= now;
        const known = bucket.remaining !== null && !expired;
        return <div className="agy-quota-row" key={bucket.key} data-low={known && bucket.remaining <= 20}>
          <span className="agy-quota-window">{bucket.window}</span>
          {known ? <progress value={bucket.remaining} max={100} aria-label={`${group.name} ${bucket.window} ${tr("剩余额度")}`}/> : <span className="agy-empty-track"/>}
          <strong>{known ? `${bucket.remaining}%` : "—"}</strong>
          <span className="agy-quota-reset" title={bucket.reset ? new Date(bucket.reset).toLocaleString() : undefined}><Clock3 size={12}/>{quotaResetLabel(bucket.reset, now, tr)}</span>
        </div>;
      })}
    </section>)}
    {observed && <div className="agy-quota-observed">{stale ? tr("历史读数 ·") : tr("读取于")} <time dateTime={new Date(observed).toISOString()}>{new Date(observed).toLocaleString()}</time></div>}
  </div>;
}

export function AntigravityAccountsPanel({ model, running, environmentBusy, onRename, proxySources = [], onStopDefault, onOpenCLI, onLoginCLI }) {
  const tr = useTranslation();
  const [adding, setAdding] = useState(false);
  const [label, setLabel] = useState("");
  const [node, setNode] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [rowErrors, setRowErrors] = useState({});
  const [settings, setSettings] = useState({});
  const [showScheduling, setShowScheduling] = useState(false);
  const [cli, setCli] = useState(null);
  const [usage, setUsage] = useState({});
  const [usageBusy, setUsageBusy] = useState("");
  const [exporting, setExporting] = useState("");
  const [notice, setNotice] = useState("");
  const [now, setNow] = useState(Date.now);
  const mutation = useRef(false);
  const cliVersion = useRef(0);
  const { refresh } = model;
  const rows = model.catalog?.instances || [];
  const ids = rows.map(row => row.id).join(",");
  useEffect(() => { void refresh(true); }, [refresh, running]);
  useEffect(() => {
    if (!running) { setCli(null); return; }
    const controller = new AbortController();
    const load = async () => {
      const version = cliVersion.current;
      try {
        const value = await api("/desktop-instances/cli", undefined, undefined, {}, { signal: controller.signal });
        if (!controller.signal.aborted && version === cliVersion.current) {
          setCli(value);
          setUsage(current => ({ ...value.usage, ...current }));
        }
      } catch (e) { if (!controller.signal.aborted) setError(e.message); }
    };
    void load();
    // Status reads local credential files only; quotas are refreshed explicitly.
    const interval = setInterval(() => { if (!document.hidden) void load(); }, 15000);
    return () => { controller.abort(); clearInterval(interval); };
  }, [running, ids]);
  useEffect(() => {
    const interval = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(interval);
  }, []);
  const busy = saving || environmentBusy || Boolean(model.pending);
  const mode = cli?.scheduling?.mode || "balanced";
  const enabled = cli?.scheduling?.enabled || [];
  const schedulingLabel = mode === "sequential" ? tr("按列表顺序优先") : tr("均衡分配");
  const readUsage = async (row) => {
    setRowErrors(current => ({ ...current, [row.id]: "" }));
    try {
      const value = await api("/desktop-instances/" + row.id + "/cli-usage");
      setUsage(current => ({ ...current, [row.id]: value }));
      setNow(Date.now());
    } catch (e) { setRowErrors(current => ({ ...current, [row.id]: e.message })); }
  };
  async function query(rowsToRead) {
    if (mutation.current) return;
    mutation.current = true;
    try { for (const row of rowsToRead) { setUsageBusy(row.id); await readUsage(row); } }
    finally { setUsageBusy(""); mutation.current = false; }
  }
  // The account's CLI home holds the OAuth grant; the server reads it and the
  // desktop shell writes it through a save panel, so no secret enters the DOM.
  async function exportCredential(row) {
    if (exporting) return;
    setNotice("");
    setRowErrors(current => ({ ...current, [row.id]: "" }));
    setExporting(row.id);
    try {
      const value = await api("/desktop-instances/" + row.id + "/cli-credential");
      const text = JSON.stringify(value.credential, null, 2) + "\n";
      const filename = value.filename || "antigravity-credential.json";
      if (nativeAvailable()) {
        if (await native("saveJSONFile", { text, filename })) setNotice(tr("已保存") + " " + filename);
      } else {
        const url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
        const link = document.createElement("a");
        link.href = url; link.download = filename; link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
        setNotice(tr("已保存") + " " + filename);
      }
    } catch (e) {
      setRowErrors(current => ({ ...current, [row.id]: e.message }));
    } finally {
      setExporting("");
    }
  }
  async function update(row, action, body) {
    if (mutation.current) return;
    mutation.current = true;
    if (action === "cli-default") cliVersion.current++;
    setSaving(true); setRowErrors(current => ({ ...current, [row.id]: "" }));
    try {
      const value = await api("/desktop-instances/" + row.id + "/" + action, body);
      if (action === "cli-default") setCli(current => ({ ...current, ...value }));
      else await refresh();
    } catch (e) { setRowErrors(current => ({ ...current, [row.id]: e.message })); }
    finally {
      if (action === "cli-default") cliVersion.current++;
      setSaving(false); mutation.current = false;
    }
  }
  async function updateScheduling(body) {
    if (mutation.current) return;
    mutation.current = true;
    cliVersion.current++;
    setSaving(true); setError("");
    try {
      const value = await api("/desktop-instances/cli-scheduling", body);
      setCli(current => ({ ...current, ...value }));
    } catch (e) { setError(e.message); }
    finally { cliVersion.current++; setSaving(false); mutation.current = false; }
  }
  async function add(event) {
    event.preventDefault();
    if (mutation.current) return;
    mutation.current = true;
    setSaving(true); setError("");
    try {
      // Save the account and proxy together so a failed node never leaves a
      // half-configured profile or opens authorization through another exit.
      const profile = await api("/desktop-instances", {label: label.trim(), proxy_node_id: node});
      setLabel(""); setNode(""); setAdding(false);
      await refresh();
      if (running && onLoginCLI) await onLoginCLI(profile);
    } catch (e) { setError(e.message); }
    finally { setSaving(false); mutation.current = false; }
  }
  return <section className="claude-profiles agy-profiles" aria-label={tr("Antigravity 账号管理")}>
    <div className="claude-toolbar">
      <div className="claude-toolbar-title"><h4>{tr("账号列表")}<span>{rows.length}</span></h4>
        <span className="claude-toolbar-status">{tr("{0} 个运行中", rows.filter(row => row.running).length)} · {rows.filter(row => enabled.includes(row.id)).length} {tr("个启用调度")}</span></div>
      <div className="claude-toolbar-actions">
        <button aria-expanded={showScheduling} aria-controls="agy-scheduling" onClick={() => setShowScheduling(open => !open)}><SlidersHorizontal size={14}/>{schedulingLabel}</button>
        <button disabled={!running || busy || !!usageBusy || !rows.length} onClick={() => query(rows)}><RefreshCw size={14} className={usageBusy ? "agy-spinning" : ""}/>{tr("刷新额度")}</button>
        <button className="primary" disabled={busy || !!usageBusy || model.catalog?.supported === false} onClick={() => setAdding(!adding)} aria-expanded={adding}><Plus size={15}/>{tr("添加账号")}</button>
      </div>
    </div>
    {showScheduling && <div id="agy-scheduling" className="agy-scheduling">
      <label>{tr("新会话分配")}
        <InlineSelect aria-label={tr("新会话分配")} value={mode} disabled={!running || !cli || busy || !!usageBusy}
          onValueChange={value => updateScheduling({ mode: value })}>
          <option value="balanced">{tr("均衡分配")}</option>
          <option value="sequential">{tr("按列表顺序优先")}</option>
        </InlineSelect>
      </label>
      <div>
        {cli?.pinned_id && <button className="quiet-button" disabled={busy || !!usageBusy || !running}
          onClick={() => update({ id: "auto" }, "cli-default", {})}>{tr("自动选择账号")}</button>}
        {rowErrors.auto && <p className="account-error" role="alert">{rowErrors.auto}</p>}
      </div>
    </div>}
    {adding && <form className="claude-add-form agy-add-form" onSubmit={add}>
      <label>{tr("账号备注")}<input autoFocus maxLength={100} value={label} onChange={e => setLabel(e.target.value)} placeholder={tr("例如：工作账号")}/></label>
      <label>{tr("账号出口")}<AccountProxySelect sources={proxySources} value={node} onChange={setNode} disabled={saving}/></label>
      <p className="agy-form-help">{tr("授权、额度查询和 CLI 使用同一账号出口。每个账号独立保存登录资料。")}</p>
      <div className="agy-form-actions"><button className="primary" disabled={busy}>{saving ? tr("保存中…") : running ? tr("开始授权") : tr("保存账号")}</button>
        <button type="button" disabled={saving} onClick={() => setAdding(false)}>{tr("取消")}</button></div>
    </form>}
    {error && <p className="account-error" role="alert">{error}</p>}
    {notice && <p className="agy-form-help" role="status">{notice}</p>}
    {!running && <p className="claude-profile-note">{tr("启动 Cage 环境后即可登录账号、打开 CLI 和查询额度。")}</p>}
    <div className="claude-profile-list" role="region" aria-label={tr("账号列表")}>
      {model.catalog === null && <p className="claude-profile-note">{tr("正在读取账号…")}</p>}
      {rows.map(row => {
        const state = cli?.instances?.[row.id];
        const selected = cli?.selected_id === row.id;
        const sourceNode = proxySources.flatMap(s => s.nodes || []).find(n => n.id === row.proxy_node_id);
        const selector = row.number > 0 ? row.number : row.id;
        return <article className="claude-profile agy-profile" key={row.id} aria-label={row.label} data-selected={selected}>
          <div className="claude-profile-heading">
            <span className="claude-profile-avatar"><img src={logo} alt=""/></span>
            <div className="claude-profile-identity">
              <div className="claude-profile-name"><h4>{row.number > 0 && <span className="agy-account-number">#{String(row.number).padStart(2, "0")} </span>}{state?.email || row.label}</h4>
                {row.running && <span className="claude-profile-active-chip">{tr("运行中")}</span>}
                <button className="icon-button claude-profile-edit" disabled={busy} aria-label={tr("修改备注")} onClick={() => onRename(row)}><Pencil size={14}/></button>
              </div>
              <div className="claude-profile-meta">
                <span className="claude-status-pill" data-ready={!!state?.signed_in}><Terminal size={11}/>{state?.signed_in ? tr("CLI 已登录") : state?.available === false ? tr("CLI 未安装") : state ? tr("CLI 未登录") : tr("CLI 状态待查询")}</span>
                <span className="claude-status-pill" data-ready={row.running}><Monitor size={11}/>{row.running ? "Desktop" : tr("Desktop 未启动")}</span>
                {state?.email && <span className="claude-profile-email">{row.label}</span>}
              </div>
            </div>
            <button className={`agy-default-button ${selected ? "is-selected" : ""}`} disabled={selected || !running || busy || !!usageBusy}
              onClick={() => update(row, "cli-default", {})} title={tr("新启动的 CLI 使用此账号及其代理")}>
              {selected && <Check size={12}/>} {selected ? tr("CLI 默认") : tr("设为默认")}
            </button>
          </div>
          <div className="agy-profile-route"><Globe2 size={12}/><span>{sourceNode?.name || (row.proxy_node_id ? tr("节点已不可用") : tr("跟随环境出口"))}</span></div>
          <p className="claude-profile-command"><span>{tr("终端")}</span><code>cage account run {selector}</code></p>
          <label className="agy-scheduling-switch">
            <input type="checkbox" role="switch" aria-label={`${state?.email || row.label} ${tr("参与自动分配")}`}
              checked={enabled.includes(row.id)} disabled={!running || !cli || busy || !!usageBusy || (!state?.signed_in && !enabled.includes(row.id))}
              onChange={event => updateScheduling({ id: row.id, enabled: event.target.checked })}/>
            {tr("参与自动分配")}
          </label>
          <AccountQuota payload={usage[row.id]} now={now} loading={usageBusy === row.id}/>
          {settings[row.id] && <div className="agy-profile-settings">
            <label className="claude-config-field">{tr("账号出口")}<AccountProxySelect sources={proxySources} value={row.proxy_node_id}
              label={`${row.label} ${tr("账号出口")}`} disabled={busy || row.running || !!usageBusy} onChange={node => update(row,"metadata",{proxy_node_id:node})}/></label>
            <p className="agy-form-help">{tr("关闭该账号的 Desktop 和 CLI 后可切换出口。在设置的网络页面添加代理节点。")}</p>
            <p className="agy-command-help"><code>cage account use {selector}</code><span>{tr("切换默认账号")}</span></p>
          </div>}
          {rowErrors[row.id] && <p className="account-error" role="alert">{rowErrors[row.id]}</p>}
          <div className="claude-profile-actions">
            {onOpenCLI && <button className="quiet-button" disabled={!running || busy} onClick={() => onOpenCLI(row)}><Terminal size={14}/>{tr("打开命令行")}</button>}
            {onLoginCLI && <button className="quiet-button" disabled={!running || busy} onClick={() => onLoginCLI(row)}>{state?.signed_in ? tr("重新授权 CLI") : tr("授权 CLI")}</button>}
            <button className="quiet-button" disabled={!running || busy || !!exporting || !state?.signed_in} aria-busy={exporting === row.id}
              title={tr("导出登录 JSON")} onClick={() => exportCredential(row)}><Download size={14}/>{tr("导出登录 JSON")}</button>
            <button className="quiet-button" disabled={!running || busy} onClick={() => model.act(row,"start")}><Monitor size={14}/>{tr("打开 Desktop")}</button>
            <button className={`quiet-button claude-config-toggle ${settings[row.id] ? "open" : ""}`} aria-expanded={!!settings[row.id]} onClick={() => setSettings(current => ({...current,[row.id]:!current[row.id]}))}><SlidersHorizontal size={14}/>{tr("设置")}</button>
            {row.running && <button className="quiet-button" disabled={busy} onClick={e => row.id === "default" ? onStopDefault(e.currentTarget) : model.act(row,"stop",false,false,e.currentTarget)}>{tr("关闭实例")}</button>}
            <button className="claude-usage-trigger" disabled={!running || busy || !!usageBusy} onClick={() => query([row])} title={tr("通过该账号出口查询最新额度")}>
              <RefreshCw size={12} className={usageBusy === row.id ? "agy-spinning" : ""}/>{usageBusy === row.id ? tr("读取中…") : tr("读取额度")}</button>
            {rows.length > 1 && <button className="icon-button claude-profile-delete" disabled={!running || busy || !!usageBusy} aria-label={tr("删除实例")} onClick={e => model.remove(row,e.currentTarget)}><Trash2 size={15}/></button>}
          </div>
        </article>;
      })}
    </div>
    <div className="agy-cli-hint"><Terminal size={13}/><span><code>cage account list</code> {tr("查看账号")}<span className="agy-hint-separator">/</span><code>cage account use &lt;编号&gt;</code> {tr("切换账号")}</span></div>
  </section>;
}
