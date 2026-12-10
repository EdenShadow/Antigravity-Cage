import assert from "node:assert/strict";
import {mkdir} from "node:fs/promises";
import {createWorkbench} from "./workbench-fixture.mjs";
const id = "a".repeat(24);
const {browser,page,state,errors} = await createWorkbench({waitForReady:false});
try {
 state.status.ready = state.status.vm_running = true;
 state.status.account_desktops_supported = true;
 state.terminals = [{id:"label-login",kind:"agy-login",title:"Agy 账号登录",workspace:state.settings.workspace,claude_account_id:id,claude_account_source:"managed",closed:false}];
 await page.route("**/api/claude-accounts**", route => route.fulfill({json:{accounts:[{id,label:"Legacy Claude account",number:9}],scheduling:{mode:"balanced",switch_policy:"ask"}}}));
 await page.route("**/api/desktop-instances**", route => route.fulfill({json:{supported:true,instances:[{id,account_id:id,label:"Test2",number:2,running:false}],accounts:[],redirects:{}}}));
 await page.reload();
 const login = page.getByRole("tab",{name:/Antigravity 账号登录.*Test2/});
 await login.waitFor();await login.click();
 await page.locator(".terminal-detail").filter({hasText:"Antigravity · Test2"}).waitFor();
 assert.equal(await page.locator(".current-title").innerText(),"Antigravity 账号登录");
 assert.equal(await page.locator(".terminal-detail").innerText(),"Antigravity · Test2");
 assert.ok(!(await page.locator(".workspace").innerText()).includes("Legacy Claude account"));
 assert.equal(await login.locator(".claude-tab-profile").innerText(),"Test2");
 assert.deepEqual(errors,[]);
 await mkdir("artifacts",{recursive:true});
 await page.screenshot({path:"artifacts/antigravity-terminal-labels.png"});
 console.log("Antigravity login title, sidebar account name and header use Test2 from the Google registry, including existing sessions.");
} finally {await browser.close();}
