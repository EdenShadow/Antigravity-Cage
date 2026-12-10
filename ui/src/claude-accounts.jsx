import React, {useCallback, useEffect, useRef, useState} from "react";
import {Pencil, Plus, Trash2} from "lucide-react";
import {InlineSelect} from "./inline-select";
import {api} from "./api";
import {useTranslation} from "./interface-language.mjs";
import logo from "./logo.png";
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

export function AntigravityAccountsPanel({ model, running, environmentBusy, onRename, proxySources, onStopDefault, onOpenCLI, onLoginCLI }) {
  const tr = useTranslation();
  const [adding, setAdding] = useState(false);
  const [label, setLabel] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const { refresh } = model;
  useEffect(() => { void refresh(true); }, [refresh, running]);
  // `agy login --status` reads each profile's own HOME, so one account can be
  // signed in on the command line while another is not.
  const [cli, setCli] = useState(null);
  const [usage, setUsage] = useState({});
  const [usageBusy, setUsageBusy] = useState("");
  // Reading a quota reaches Google, so it happens only when asked for.
  const readUsage = async (row) => {
    setUsageBusy(row.id);
    setError("");
    try {
      const value = await api("/desktop-instances/" + row.id + "/cli-usage");
      setUsage(current => ({ ...current, [row.id]: value }));
    } catch (e) { setError(e.message); }
    finally { setUsageBusy(""); }
  };
  useEffect(() => {
    if (!running) { setCli(null); return; }
    let cancelled = false;
    api("/desktop-instances/cli")
      .then(value => { if (!cancelled) setCli(value); })
      .catch(() => { if (!cancelled) setCli(null); });
    return () => { cancelled = true; };
  }, [running, rows.length]);
  const rows = model.catalog?.instances || [];
  const busy = saving || environmentBusy || Boolean(model.pending);
  async function add(event) {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      const profile = await api("/desktop-instances", {label: label.trim()});
      setLabel(""); setAdding(false);
      await refresh();
      if (running) await model.act(profile, "start");
    } catch (e) { setError(e.message); }
    finally { setSaving(false); }
  }
  return <section className="claude-profiles" aria-label={tr("Antigravity 账号管理")}>
    <div className="claude-toolbar">
      <div className="claude-toolbar-title"><h4>{tr("账号列表")}<span>{rows.length}</span></h4></div>
      <div className="claude-toolbar-actions"><button className="primary" disabled={busy || model.catalog?.supported === false}
        onClick={() => setAdding(!adding)} aria-expanded={adding}><Plus size={15}/>{tr("添加账号")}</button></div>
    </div>
    {adding && <form className="claude-add-form" onSubmit={add}>
      <label>{tr("账号备注")}<input autoFocus maxLength={100} value={label} onChange={e=>setLabel(e.target.value)} placeholder="Google 账号"/></label>
      <button className="primary" disabled={busy}>{running ? tr("打开 Desktop") : tr("保存")}</button>
      <button type="button" onClick={()=>setAdding(false)}>{tr("取消")}</button>
    </form>}
    {error && <p className="account-error" role="alert">{error}</p>}
    <p className="claude-profile-note">{running ? tr("在对应桌面点击 Continue with Google 登录。每个账号使用自己的应用资料、浏览器和密钥环。") : tr("启动 Cage 环境后即可打开桌面并使用 Google 登录。")}</p>
    <div className="claude-profile-list" role="region" aria-label={tr("账号列表")}>
      {rows.map(row=><article className="claude-profile" key={row.id} aria-label={row.label}>
        <div className="claude-profile-heading">
          <span className="claude-profile-avatar"><img src={logo} alt=""/></span>
          <div className="claude-profile-identity">
            <div className="claude-profile-name"><strong>{row.label}</strong>
              <button className="icon-button claude-profile-edit" disabled={busy} aria-label={tr("修改备注")} onClick={()=>onRename(row)}><Pencil size={14}/></button>
            </div>
            <div className="claude-profile-meta">{row.running ? tr("运行中") : tr("未启动")}
              {(() => {
                const state = cli?.instances?.[row.id];
                if (!state) return null;
                if (!state.available) return <> · {tr("命令行不可用")}</>;
                return <> · {tr("命令行")} {state.signed_in ? tr("已登录 {0}", state.email) : tr("未登录")}</>;
              })()}
            </div>
          </div>
        </div>
        {row.account_id && !!proxySources?.length && <label className="claude-profile-config">{tr("账号出口")}
          <InlineSelect inline aria-label={tr("账号出口")} value={row.proxy_node_id || ""} disabled={busy || row.running}
            onValueChange={async node => {
              setSaving(true); setError("");
              try { await api("/desktop-instances/"+row.id+"/metadata",{proxy_node_id:node}); await refresh(); }
              catch (e) { setError(e.message); } finally { setSaving(false); }
            }}>
            <option value="">{tr("跟随环境出口")}</option>
            {proxySources.map(source=><optgroup key={source.id} label={source.name}>{source.nodes.map(n=><option key={n.id} value={n.id} disabled={!!n.blocked_reason}>{n.name}</option>)}</optgroup>)}
          </InlineSelect></label>}
        {usage[row.id]?.groups?.length > 0 && <div className="claude-profile-quota">
          {usage[row.id].groups.flatMap(group => group.buckets.map(bucket =>
            <span key={group.name + bucket.window} title={group.name + (bucket.reset_time ? " · " + tr("重置时间 {0}", new Date(bucket.reset_time).toLocaleString()) : "")}>
              {bucket.window === "weekly" ? tr("本周") : bucket.window} {Math.round((bucket.remaining_fraction ?? 0) * 100)}%
            </span>))}
        </div>}
        <div className="claude-profile-actions">
          <button className="primary" disabled={!running || busy} onClick={()=>model.act(row,"start")}>{tr("打开 Desktop")}</button>
          {onOpenCLI && <button disabled={!running || busy} onClick={()=>onOpenCLI(row)}>{tr("打开命令行")}</button>}
          {onLoginCLI && <button disabled={!running || busy} onClick={()=>onLoginCLI(row)}>{tr("登录命令行")}</button>}
          {running && <button disabled={busy || usageBusy === row.id} onClick={()=>readUsage(row)}>{usageBusy === row.id ? tr("读取中…") : tr("读取额度")}</button>}
          {row.running && <button disabled={busy} onClick={e=>row.id==="default" ? onStopDefault(e.currentTarget) : model.act(row,"stop",false,false,e.currentTarget)}>{tr("关闭实例")}</button>}
          {rows.length > 1 && <button className="icon-button claude-profile-delete" disabled={!running || busy} aria-label={tr("删除实例")} onClick={e=>model.remove(row,e.currentTarget)}><Trash2 size={15}/></button>}
        </div>
      </article>)}
    </div>
  </section>;
}
