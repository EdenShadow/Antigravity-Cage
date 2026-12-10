import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {createWorkbench,chooseInline} from './workbench-fixture.mjs';
const {browser,page,state,errors}=await createWorkbench({waitForReady:false});
page.setDefaultTimeout(8000);page.on('console',msg=>{if(msg.type()==='error')console.log('BROWSER ERROR',msg.text());});
const first='a'.repeat(24),second='b'.repeat(24);
const rows=[{id:'default',number:0,label:'默认 Desktop',running:false},{id:first,account_id:first,number:1,label:'工作账号',running:false,proxy_node_id:'fixture-node'},{id:second,account_id:second,number:2,label:'个人账号',running:false}];
let selected='default',failUsage=false;
const reads=[],creates=[],updates=[],cached={};
const payload=()=>({observed_at:Math.floor(Date.now()/1000),groups:[{name:'Gemini 3 Pro',buckets:[{window:'5h',remaining_fraction:.76,reset_time:new Date(Date.now()+65*60000).toISOString()},{window:'weekly',remaining_fraction:.42,reset_time:new Date(Date.now()+9*3600000).toISOString()}]},{name:'Claude Sonnet',buckets:[{window:'5h',remaining_fraction:.15},{window:'weekly',remaining_fraction:0}]}]});
try {
 state.status.ready=state.status.vm_running=true;state.status.account_desktops_supported=true;state.appearance.mode='dark';
 await page.route('**/api/desktop-instances**',async route=>{
  const req=route.request(),path=new URL(req.url()).pathname.replace('/api','');
  if(path==='/desktop-instances/cli')return route.fulfill({json:{installed:true,selected_id:selected,usage:cached,instances:Object.fromEntries(rows.map(r=>[r.id,{available:true,signed_in:true,email:r.id==='default'?'default@example.test':r.id===first?'work@example.test':'personal@example.test'}]))}});
  if(path==='/desktop-instances') {
   if(req.method()==='POST'){const body=req.postDataJSON();creates.push(body);const row={id:'c'.repeat(24),number:3,label:body.label,running:false,proxy_node_id:body.proxy_node_id};rows.push(row);return route.fulfill({json:row});}
   return route.fulfill({json:{supported:true,instances:rows,accounts:rows,redirects:{}}});
  }
  const [,id,action]=path.split('/').slice(1);
  if(action==='cli-usage'){reads.push(id);if(failUsage)return route.fulfill({status:502,contentType:'text/plain; charset=utf-8',body:'代理连接失败'});cached[id]=payload();return route.fulfill({json:cached[id]});}
  if(action==='cli-default'){selected=id;return route.fulfill({json:{selected_id:id}});}
  if(action==='metadata'){const body=req.postDataJSON();updates.push({id,...body});Object.assign(rows.find(r=>r.id===id),body);return route.fulfill({json:rows.find(r=>r.id===id)});}
  return route.fallback();
 });
 await page.reload();await page.getByRole('button',{name:'Antigravity 账号管理',exact:true}).click();
 const work=page.getByRole('article',{name:'工作账号',exact:true});
 await work.getByText('CLI 已登录',{exact:true}).waitFor();assert.equal(reads.length,0);
 await work.getByRole('button',{name:'读取额度',exact:true}).click();
 await work.getByRole('progressbar',{name:'Gemini 3 Pro 5h 剩余额度'}).waitFor();
 assert.equal(await work.getByRole('progressbar').count(),4);
 assert.equal(await work.getByRole('progressbar',{name:'Claude Sonnet 7d 剩余额度'}).getAttribute('value'),'0');
 await work.getByRole('button',{name:'设为默认',exact:true}).click();await work.getByRole('button',{name:'CLI 默认',exact:true}).waitFor();assert.equal(selected,first);
 await work.getByRole('button',{name:'设置',exact:true}).click();await chooseInline(page.getByRole('combobox',{name:'工作账号 账号出口',exact:true}),'');
 await page.waitForFunction(()=>document.querySelectorAll('.agy-profile-route')[1]?.textContent?.includes('跟随环境出口'));assert.equal(updates.at(-1).proxy_node_id,'');await chooseInline(page.getByRole('combobox',{name:'工作账号 账号出口',exact:true}),'fixture-node');
 await work.getByRole('button',{name:'设置',exact:true}).click();failUsage=true;
 await work.getByRole('button',{name:'读取额度',exact:true}).click();await work.getByRole('alert').waitFor();assert.equal(await work.getByRole('progressbar').count(),4);
 failUsage=false;await page.getByRole('button',{name:'刷新额度',exact:true}).click();await page.waitForFunction(()=>document.querySelectorAll('.agy-quota-row progress').length===12);assert.equal(reads.length,5);
 await mkdir('artifacts',{recursive:true});await page.getByRole('region',{name:'账号列表',exact:true}).evaluate(el=>{el.scrollTop=0;});await page.screenshot({path:'artifacts/antigravity-accounts-desktop.png'});
 for(const width of [520,375]){await page.setViewportSize({width,height:900});const size=await page.evaluate(()=>({width:innerWidth,scroll:document.documentElement.scrollWidth}));assert.ok(size.scroll<=size.width+1,JSON.stringify(size));}
 await page.screenshot({path:'artifacts/antigravity-accounts-mobile.png'});await page.setViewportSize({width:1280,height:850});
 await page.getByRole('button',{name:'添加账号',exact:true}).click();const form=page.locator('.agy-add-form');await form.locator('input').fill('新账号');await chooseInline(page.getByRole('combobox',{name:'账号出口',exact:true}),'fixture-node');await form.getByRole('button',{name:'开始授权',exact:true}).click();await page.getByRole('button',{name:'Antigravity 账号管理',exact:true}).click();await page.getByRole('article',{name:'新账号',exact:true}).waitFor();
 assert.deepEqual(creates,[{label:'新账号',proxy_node_id:'fixture-node'}]);const before=reads.length;await page.reload();await page.getByRole('button',{name:'Antigravity 账号管理',exact:true}).click();await page.getByRole('article',{name:'工作账号',exact:true}).getByRole('progressbar',{name:'Gemini 3 Pro 5h 剩余额度'}).waitFor();assert.equal(reads.length,before);assert.deepEqual(errors,[]);
 console.log('Antigravity accounts: grouped quota, zero balance, refresh, default, proxy, atomic add and responsive layout passed.');
}catch(e){await page.screenshot({path:'/tmp/agy-smoke-failure.png'});console.log('PAGE ERRORS',errors);console.log((await page.locator('body').innerText()).slice(-4000));throw e;}finally{await browser.close();}
