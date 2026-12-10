import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const { browser, page, errors } = await createWorkbench({
  async beforeNavigate(page, state) {
    state.status.ready = state.status.vm_running = true;
    state.tabs.push(
      { id: "authorization", kind: "web", title: "账号授权", url: "https://accounts.google.com/", login: true, incognito: true },
      { id: "regular", kind: "web", title: "测试普通", url: "https://example.test/" },
    );
    state.active = "regular";
    await page.route("**/api/browser/new", async route => {
      const { incognito, url } = route.request().postDataJSON();
      const tab = { id: `new-${++state.sequence}`, kind: "web", title: "新标签页", incognito, url };
      state.tabs.push(tab);
      state.active = tab.id;
      await route.fulfill({ json: tab });
    });
  },
});
try {
  page.setDefaultTimeout(8000);
  const authorization = page.getByRole("tab", { name: "无痕 · 账号授权", exact: true });
  const regular = page.getByRole("tab", { name: "测试普通", exact: true });
  const plus = page.getByRole("button", { name: "新建网页", exact: true });
  const shortcut = process.platform === "darwin" ? "Meta+t" : "Control+t";
  async function checkNewTab(open, expectedIncognito) {
    const request = page.waitForRequest("**/api/browser/new");
    await open();
    assert.equal((await request).postDataJSON().incognito, expectedIncognito);
    await page.getByRole("tab", { selected: true, exact: true, name: expectedIncognito ? "无痕 · 新标签页" : "新标签页" }).waitFor();
  }
  async function select(tab) {
    await tab.click();
    await tab.and(page.getByRole("tab", { selected: true })).waitFor();
  }

  await checkNewTab(() => page.getByRole("button", { name: "打开浏览器", exact: true }).click(), true);
  await select(regular);
  await checkNewTab(() => plus.click(), true);
  await select(authorization);
  await checkNewTab(() => plus.click(), true);
  await select(regular);
  await checkNewTab(() => page.keyboard.press(shortcut), true);
  await page.getByRole("button", { name: "浏览器菜单", exact: true }).click();
  await checkNewTab(() => page.getByRole("menuitem", { name: "新建普通标签", exact: true }).click(), false);
  assert.deepEqual(errors, []);
  console.log("The browser entry, + and keyboard shortcut use private tabs. The ordinary tab menu remains available.");
} finally {
  await browser.close();
}
