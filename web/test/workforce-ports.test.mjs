import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {createHash} from 'node:crypto';
import esbuild from 'esbuild';
const built=await esbuild.build({stdin:{contents:"export {useWorkforcePorts,workforcePortsKey} from './src/direction2/api/workforce-ports';export {createApp} from 'vue';",resolveDir:process.cwd(),loader:'ts'},bundle:true,write:false,format:'esm',platform:'node',define:{'import.meta.env.VITE_PLATFORM_REAL':'false'}});
const {createApp,useWorkforcePorts,workforcePortsKey}=await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);
test('Original Workforce transport can be replaced as a complete group without a Mock fallback merge',()=>{
 const app=createApp({});const prototype=app.runWithContext(useWorkforcePorts);
 assert.equal(typeof prototype.workforceApi.getEmployee,'function');
 const supplied={workforceApi:{getEmployee:()=> 'real'},resourcesApi:{},tasksApi:{}};
 app.provide(workforcePortsKey,supplied);
 const actual=app.runWithContext(useWorkforcePorts);
 assert.equal(actual,supplied);assert.equal(actual.workforceApi.getEmployee(),'real');
 assert.equal(actual.workforceApi.testChannelConnection,undefined);
});
// Baseline is the Workforce design source, not Platform*.
// The employee settings layout uses both scoped and shared rules; pin both. Channel onboarding keeps the approved narrow QR layout.
// Updated 2026-11-22: unified dirty-card border/pill styling, multiline role truncation, channel tab status dots, and legacy access list polish.
// The existing quick-create styles are pinned at their new reusable component boundary.
// The directory header uses D2PageHeader; its old local header styles were removed in 3a14d2f.
// Updated 2026-12-21: minimalist visual polish for WorkforceDirectoryList (pure-white secondary buttons, open filter bar, borderless metadata, clean card footer).
// Updated 2026-12-27: remove detail header vertical divider on hero-channel-logos and render overview KPI success rate in neutral primary ink with subtle semantic status indicator (#118).
const baseline={"components/workforce/workforce-shared.css": "3faa7a7ab417774baedbc329c49857461f6c934231793bb9d9023bd31bfebc1d", "views/WorkforceView.vue": "b90556f7bfe27bcd3e8e096736826c8dcc3dfef69424e1e702b2f49ba9965b19", "components/workforce/WorkforceDirectoryList.vue": "305eaca173ec7cc9abd68eee6b8548b75f59a4e39fc91a4054ba6983587807bb", "components/workforce/EmployeeCreateModal.vue": "57cfd5631ff1be1869a7da22d122a35ceee759d93906ad98dcade588dbd3abb8", "components/workforce/WorkforceChannelsTab.vue": "180fb209c1a608f3e26258cf2e29497161a0d5e7a87276d1b026d81433432a80", "components/workforce/WorkforceRulesTab.vue": "074c321dad425e07f1e6b580e4f035a904b294c7e8709714b377f846ca6b768b", "components/workforce/WorkforceTriggersTab.vue": "8c5ceba0eb6982fc0b8c9082bd352a6cb24eea572decb710c57b9446927bdfb2"};
test('Original Workforce styles retain baseline including approved notice color unification',async()=>{
 for(const [file,hash]of Object.entries(baseline)){
  const source=await fs.readFile(`src/direction2/${file}`,'utf8');
  assert.equal(createHash('sha256').update(file.endsWith('.css') ? source : source.split('<style')[1]).digest('hex'),hash,file);
 }
});

test('Approved original channel changes preserve layout and show actual status',async()=>{
 const source=await fs.readFile('src/direction2/components/workforce/WorkforceChannelsTab.vue','utf8');
 const workforceZh=await fs.readFile('src/direction2/i18n/locales/zh-CN/workforce.ts','utf8');
 const template=source.slice(source.indexOf('</script>'));
 for(const text of ['class="qr-pane-body"','class="qr-details"','class="onboarding-form-pane"',"t('workforce.channels.feishuStatusTitle')","t('workforce.channels.wecomStatusTitle')","t('workforce.channels.dingtalkStatusTitle')","connectionState === 'connected'","permissionReady === true",'WorkforceConnectionStatus',"t('workforce.channels.feishuOpenTesterAction')"]) assert.ok(source.includes(text),text);
 for(const text of ['智能机器人状态','规则命中测试器']) assert.ok(workforceZh.includes(text),text);
 for(const text of ['解绑','Encrypt Key','Verification Token','可按需读取研发中心与基础架构部通讯录架构']) assert.ok(!template.includes(text),text);
 for(const text of ['Encrypt Key','Verification Token','可按需读取研发中心与基础架构部通讯录架构']) assert.ok(!workforceZh.includes(text),text);
});

test('AI Employee detail header omits vertical divider and overview KPI success rate uses neutral primary ink',async()=>{
 const sharedCss=await fs.readFile('src/direction2/components/workforce/workforce-shared.css','utf8');
 const viewSource=await fs.readFile('src/direction2/views/WorkforceView.vue','utf8');
 const heroRules=[...sharedCss.matchAll(/\.hero-channel-logos\s*\{[^}]*\}/g)].map(m=>m[0]);
 assert.ok(heroRules.length>=1,'expected .hero-channel-logos rule');
 for(const rule of heroRules){
  assert.doesNotMatch(rule,/border-left|border-right/,'.hero-channel-logos must not use standalone vertical bar divider');
 }
 const valRule=/\.s-val\s*\{[^}]*\}/.exec(sharedCss)?.[0] ?? '';
 assert.match(valRule,/color:\s*var\(--id-text-primary\)/);
 assert.match(valRule,/font-variant-numeric:\s*tabular-nums/);
 const statsBlock=viewSource.slice(viewSource.indexOf('class="overview-stats-grid"'),viewSource.indexOf('class="overview-quick-links"'));
 assert.doesNotMatch(statsBlock,/text-success/,'overview KPI numeral must not be tinted green');
 assert.match(statsBlock,/class="s-status-dot"/,'overview KPI status should use a subtle 6px semantic dot');
});
