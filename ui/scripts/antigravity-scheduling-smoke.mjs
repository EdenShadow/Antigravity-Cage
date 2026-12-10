import assert from "node:assert/strict";
import { chooseInline, createWorkbench } from "./workbench-fixture.mjs";

const first = "a".repeat(24);
const second = "b".repeat(24);
const rows = [
  { id: first, account_id: first, number: 1, label: "工作账号" },
  { id: second, account_id: second, number: 2, label: "其他账号" },
];
const scheduling = { mode: "balanced", enabled: [] };
const changes = [];
let pinnedID = first;
const settings = () => ({ scheduling, selected_id: pinnedID, pinned_id: pinnedID });
const { browser, page, errors } = await createWorkbench({
  async beforeNavigate(page, state) {
    state.status.ready = state.status.vm_running = true;
    state.status.account_desktops_supported = true;
    await page.route("**/api/desktop-instances**", route => {
      const { pathname } = new URL(route.request().url());
      if (pathname === "/api/desktop-instances") return route.fulfill({ json: { supported: true, instances: rows } });
      if (pathname === "/api/desktop-instances/cli") return route.fulfill({ json: {
        ...settings(), instances: { [first]: { signed_in: true }, [second]: { signed_in: true } },
      } });
      if (pathname.endsWith("/cli-scheduling")) {
        const change = route.request().postDataJSON();
        changes.push(change);
        if (change.mode) scheduling.mode = change.mode;
        if (change.enabled) scheduling.enabled.push(change.id);
        return route.fulfill({ json: settings() });
      }
      if (pathname.endsWith("/auto/cli-default")) {
        pinnedID = "";
        return route.fulfill({ json: settings() });
      }
      return route.fallback();
    });
  },
});

try {
  page.setDefaultTimeout(8500);
  await page.getByRole("button", { name: "Antigravity 账号管理", exact: true }).click();
  await page.getByRole("button", { name: "均衡分配", exact: true }).click();
  const mode = page.getByRole("combobox", { name: "新会话分配", exact: true });
  await chooseInline(mode, "sequential");
  await page.getByRole("button", { name: "按列表顺序优先", exact: true }).waitFor();
  for (const row of rows) {
    const name = `${row.label} 参与自动分配`;
    await page.getByRole("switch", { name }).click();
    await page.getByRole("switch", { name, checked: true }).waitFor();
  }
  await page.getByText(/2 个启用调度/).waitFor();
  const unpin = page.getByRole("button", { name: "自动选择账号", exact: true });
  await unpin.click();
  await unpin.waitFor({ state: "hidden" });
  await page.reload();
  await page.getByRole("button", { name: "Antigravity 账号管理", exact: true }).click();
  await page.getByRole("button", { name: "按列表顺序优先", exact: true }).waitFor();
  assert.deepEqual(changes, [{ mode: "sequential" }, { id: first, enabled: true }, { id: second, enabled: true }]);
  assert.equal(await page.getByRole("switch", { checked: true }).count(), 2);
  assert.deepEqual(errors, []);
  console.log("Antigravity policy and participation save and reload, and the fixed CLI account can be cleared.");
} finally {
  await browser.close();
}
