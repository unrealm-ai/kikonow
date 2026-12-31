import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { basename } from 'node:path';
import {Window} from 'happy-dom';
import {parse,compileScript} from '@vue/compiler-sfc';
import esbuild from 'esbuild';
const window=new Window({url:'http://127.0.0.1:5173/'});
for(const name of ['window','document','navigator','HTMLElement','Element','SVGElement','Node','Text','Comment','Image','InputEvent','MouseEvent','KeyboardEvent','HTMLInputElement','Document','MutationObserver','ResizeObserver','getComputedStyle','requestAnimationFrame','cancelAnimationFrame'])if(name==='window')globalThis.window=window;else if(window[name]!==undefined)Object.defineProperty(globalThis,name,{configurable:true,writable:true,value:typeof window[name]==='function'&&['getComputedStyle','requestAnimationFrame','cancelAnimationFrame'].includes(name)?window[name].bind(window):window[name]});
const built=await esbuild.build({stdin:{contents:"export {default as View} from './src/direction2/components/workforce/WorkforceSharingRules.vue';export {createApp,h,ref,nextTick} from 'vue';export {NDialogProvider} from 'naive-ui';",resolveDir:process.cwd(),loader:'ts'},bundle:true,write:false,format:'esm',platform:'node',define:{'import.meta.env.VITE_PLATFORM_REAL':'true','import.meta.env.DEV':'false'},plugins:[{name:'vue',setup(build){build.onLoad({filter:/\.vue$/},async({path})=>{if(basename(path) === 'WorkforceSharingPicker.vue')return {contents:"import {defineComponent,h} from 'vue';export default defineComponent({props:['kind','disabled'],emits:['pick'],setup:(p,{emit})=>()=>h('button',{disabled:p.disabled,onClick:()=>emit('pick',{selectable:true,ref:{kind:p.kind==='groups'?'group':'user',provider:p.kind==='groups'?'feishu':'web',workspace_id:'w',agent_id:'a',external_id:p.kind==='groups'?'g':'u',binding_id:'b',identity_epoch:2,identity_namespace:'chat_id'}})},'选入'+p.kind)})",loader:'ts'};const {descriptor}=parse(await fs.readFile(path,'utf8'));return {contents:compileScript(descriptor,{id:path,inlineTemplate:true}).content,loader:'ts'}})}}]});
const {View,createApp,h,ref,nextTick,NDialogProvider}=await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);
const pause=async()=>{await new Promise(r=>setTimeout(r,40));await nextTick()};
const group={kind:'group',provider:'feishu',workspace_id:'w',agent_id:'a',external_id:'g',binding_id:'b',identity_epoch:2,identity_namespace:'chat_id'};
const policy={id:'p',workspace_id:'w',agent_id:'a',name:'跨渠道共享',mode:'directed',enabled:true,version:3,sources:[group],targets:[{...group,provider:'web',external_id:'other'}]};
const button=(label)=>[...document.querySelectorAll('button')].find(b=>b.textContent.trim()===label);
async function mount(handle=()=>undefined){const calls=[],workspace=ref('w');globalThis.fetch=async(url,init={})=>{const body=init.body?JSON.parse(init.body):undefined;calls.push({url,init,body});const r=await handle(url,init,body);if(r)return r;if(url.includes('/sharing-policies'))return Response.json({sharing:{mode:'custom',version:1},items:[policy],total:1});if(url.endsWith('/resolve'))return Response.json({items:body.refs.map(ref=>({ref,name:'群名称',selectable:true,status:'active'}))});throw Error(url)};const host=document.createElement('div');document.body.append(host);const app=createApp({render:()=>h(NDialogProvider,null,{default:()=>h(View,{workspace:workspace.value,employeeId:'a',canManage:true})})});app.mount(host);await pause();return{calls,workspace,async cleanup(){app.unmount();host.remove();await pause()}}}
function input(value){const el=document.querySelector('input[placeholder="例如：研发排查按需读取客服群历史"]');el.value=value;el.dispatchEvent(new window.Event('input',{bubbles:true}))}
test('Original sharing cards edit typed cross-channel refs without changing layout',async()=>{const m=await mount((url,init,body)=>init.method==='PUT'?Response.json({...policy,...body,version:4}):undefined);try{assert.ok(document.querySelector('.sharing-rule-card'));button('编辑').click();await pause();input('新名字');await pause();button('保存共享规则').click();await pause();const write=m.calls.find(c=>c.init.method==='PUT');assert.equal(write.body.version,3);assert.equal(write.body.name,'新名字');assert.deepEqual(write.body.sources,[group]);assert.deepEqual(write.body.targets,policy.targets);assert.equal(write.init.headers.get('X-CSRF-Protection'),'1');assert.match(document.body.textContent,/策略已保存/)}finally{await m.cleanup()}});
test('Conflict keeps original sharing modal draft without retry',async()=>{const m=await mount((url,init)=>init.method==='PUT'?Response.json({error:{code:'version_conflict',message:'版本冲突'}},{status:409}):undefined);try{button('编辑').click();await pause();input('保留草稿');await pause();button('保存共享规则').click();await pause();assert.match(document.body.textContent,/版本冲突/);assert.equal(document.querySelector('input[placeholder="例如：研发排查按需读取客服群历史"]').value,'保留草稿');assert.equal(m.calls.filter(c=>c.init.method==='PUT').length,1)}finally{await m.cleanup()}});
test('Permission revocation hides shared groups and modal',{timeout:10000},async()=>{const m=await mount((url,init)=>init.method==='PUT'?Response.json({error:{message:'权限变化'}},{status:403}):undefined);try{button('编辑').click();await pause();input('新名字');await pause();button('保存共享规则').click();await pause();assert.match(document.body.textContent,/当前无权管理/);assert.equal(button('编辑'),undefined);assert.equal(button('保存共享规则'),undefined)}finally{await m.cleanup()}});
test('Late original sharing list cannot populate a different workspace',async()=>{let finish;const m=await mount(url=>url.includes('/workspaces/w/')&&url.includes('/sharing-policies')?new Promise(r=>finish=r):Response.json({sharing:{mode:'custom',version:1},items:[],total:0}));try{m.workspace.value='other';await pause();finish(Response.json({sharing:{mode:'custom',version:1},items:[policy],total:1}));await pause();assert.doesNotMatch(document.body.textContent,/跨渠道共享/)}finally{await m.cleanup()}});
test('Directed selection cannot silently widen to mutual authorization',async()=>{const m=await mount();try{button('编辑').click();await pause();const radio=[...document.querySelectorAll('.n-radio')].find(el=>el.textContent.includes('项目组'));radio.click();await pause();assert.match(document.body.textContent,/请先移除授权目标/);assert.match(document.body.textContent,/授权任务目标类型/);assert.equal(m.calls.filter(c=>c.init.method==='PUT').length,0)}finally{await m.cleanup()}});
test('Shared group delete uses policy version and explicit confirmation',async()=>{const m=await mount((url,init)=>init.method==='DELETE'?new Response(null,{status:204}):undefined);try{button('删除').click();await pause();assert.equal(m.calls.filter(c=>c.init.method==='DELETE').length,0);[...document.querySelectorAll('.n-dialog button')].find(b=>b.textContent.trim()==='删除').click();await pause();assert.ok(m.calls.find(c=>c.init.method==='DELETE').url.endsWith('/p?version=3'))}finally{await m.cleanup()}});
test('Unknown shared policy save prevents repeated write',async()=>{const m=await mount((url,init)=>init.method==='PUT'?Response.json({error:{message:'网络未知'}},{status:503}):undefined);try{button('编辑').click();await pause();input('修改');await pause();button('保存共享规则').click();await pause();assert.match(document.body.textContent,/保存结果未知/);assert.equal(button('保存共享规则').disabled,true);assert.equal(m.calls.filter(c=>c.init.method==='PUT').length,1)}finally{await m.cleanup()}});
test('Existing hidden-channel policy retains all typed refs and mode when renamed',async()=>{const legacy={...policy,sources:[{...group,provider:'dingtalk',identity_namespace:'open_conversation_id'}],targets:[{...group,provider:'web',external_id:'web-group',identity_epoch:7}]};const m=await mount((url,init,body)=>url.includes('/sharing-policies')?Response.json(init.method==='PUT'?{...legacy,...body,version:4}:{sharing:{mode:'custom',version:1},items:[legacy],total:1}):undefined);try{button('编辑').click();await pause();assert.match(document.body.textContent,/仍会原样保留/);assert.match(document.body.textContent,/钉钉 ·/);assert.match(document.body.textContent,/Web ·/);input('仅改名称');await pause();button('保存共享规则').click();await pause();const writes=m.calls.filter(c=>c.init.method==='PUT');assert.equal(writes.length,1);assert.deepEqual(writes[0].body.sources,legacy.sources);assert.deepEqual(writes[0].body.targets,legacy.targets);assert.equal(writes[0].body.mode,'directed');assert.equal(writes[0].body.version,3)}finally{await m.cleanup()}});
test('Original sharing preview shows direct direction and capability without saving or reading history',async()=>{const m=await mount(url=>url.endsWith('/preview')?Response.json({edges:[{source:group,target:policy.targets[0],history_capability:'provider_history'}]}):undefined);try{button('编辑').click();await pause();button('预览方向与读取能力').click();await pause();assert.match(document.body.textContent,/来源：飞书 · 群名称 → 授权目标：Web · 群名称/);assert.match(document.body.textContent,/来源历史能力：飞书历史接口/);assert.match(document.body.textContent,/预览不保存策略、不读取消息/);assert.equal(m.calls.filter(c=>c.init.method==='POST'&&!c.url.endsWith('/resolve')&&!c.url.endsWith('/preview')).length,0);assert.equal(m.calls.filter(c=>c.init.method==='PUT').length,0);input('修改后失效');await pause();assert.equal(document.querySelector('.sharing-preview'),null)}finally{await m.cleanup()}});
test('Original preview late response cannot survive draft edits or workspace switches',async()=>{let finish;const m=await mount(url=>url.endsWith('/preview')?new Promise(r=>finish=r):undefined);try{button('编辑').click();await pause();button('预览方向与读取能力').click();await pause();input('新草稿');await pause();finish(Response.json({edges:[{source:group,target:policy.targets[0],history_capability:'provider_history'}]}));await pause();assert.equal(document.querySelector('.sharing-preview'),null);button('预览方向与读取能力').click();await pause();m.workspace.value='other';await pause();finish(Response.json({edges:[{source:group,target:policy.targets[0],history_capability:'provider_history'}]}));await pause();assert.equal(document.querySelector('.sharing-preview'),null)}finally{await m.cleanup()}});
function searchInput(value){const el=document.querySelector('input[placeholder="搜索共享规则名称"]');el.value=value;el.dispatchEvent(new window.Event('input',{bubbles:true}))}
test('Original sharing name search and clear use read-only query and reset page',async()=>{const m=await mount(url=>url.includes('/sharing-policies?')?Response.json({sharing:{mode:'custom',version:1},items:[policy],total:41}):undefined);try{const page2=[...document.querySelectorAll('.n-pagination-item')].find(n=>n.textContent.trim()==='2');assert.ok(page2);page2.click();await pause();assert.ok(m.calls.some(c=>c.url.includes('page=2')));searchInput('  客服共享  ');await pause();button('搜索').click();await pause();const query=new URL(m.calls.filter(c=>c.url.includes('/sharing-policies?')).at(-1).url,'http://local');assert.equal(query.searchParams.get('q'),'客服共享');assert.equal(query.searchParams.get('page'),'1');button('清空搜索').click();await pause();const cleared=new URL(m.calls.filter(c=>c.url.includes('/sharing-policies?')).at(-1).url,'http://local');assert.equal(cleared.searchParams.get('q'),'');assert.equal(cleared.searchParams.get('page'),'1');assert.equal(m.calls.filter(c=>['PUT','DELETE'].includes(c.init.method)||c.init.method==='POST'&&!c.url.endsWith('/resolve')).length,0)}finally{await m.cleanup()}});
test('Original sharing drops late search results and retains uncertain-write lock while searching',async()=>{let finish;const m=await mount((url,init)=>init.method==='PUT'?Response.json({error:{message:'结果未知'}},{status:503}):url.includes('q=old')?new Promise(r=>finish=r):url.includes('q=new')?Response.json({sharing:{mode:'custom',version:1},items:[],total:0}):undefined);try{button('编辑').click();await pause();input('改名');await pause();button('保存共享规则').click();await pause();assert.equal(button('保存共享规则').disabled,true);searchInput('old');await pause();button('搜索').click();await pause();searchInput('new');await pause();button('搜索').click();await pause();finish(Response.json({sharing:{mode:'custom',version:1},items:[policy],total:1}));await pause();assert.equal(document.querySelector('.sharing-rule-card'),null);assert.match(document.body.textContent,/没有匹配名称/);assert.equal(button('保存共享规则').disabled,true);assert.equal(m.calls.filter(c=>c.init.method==='PUT').length,1)}finally{await m.cleanup()}});

for (const lastPage of [2, 3]) {
  test(`renaming the last matching sharing rule on page ${lastPage} restores the previous page`, async () => {
    const count = (lastPage - 1) * 20 + 1;
    const rules = Array.from({ length: count }, (_, i) => ({
      ...policy, id: `p${i + 1}`, name: `研发日报${i + 1}`, targets: [{ ...group, external_id: 'other' }],
    }));
    const m = await mount((url, init, body) => {
      if (init.method === 'PUT' && url.endsWith(`/sharing-policies/p${count}`)) {
        const row = rules.at(-1);
        row.name = body.name;
        return Response.json({ ...row, version: row.version + 1 });
      }
      if (!url.includes('/sharing-policies?')) return;
      const query = new URL(url, 'http://local').searchParams;
      const matches = rules.filter(rule => rule.name.includes(query.get('q')));
      const size = Number(query.get('page_size'));
      const start = (Number(query.get('page')) - 1) * size;
      return Response.json({ sharing: { mode: 'custom', version: 1 }, items: matches.slice(start, start + size), total: matches.length });
    });
    try {
      searchInput('研发');
      await pause();
      button('搜索').click();
      await pause();
      [...document.querySelectorAll('.n-pagination-item')].find(item => item.textContent.trim() === String(lastPage)).click();
      await pause();
      const names = () => [...document.querySelectorAll('.sharing-rule-card strong')].map(el => el.textContent);
      assert.deepEqual(names(), [`研发日报${count}`]);

      button('编辑').click();
      await pause();
      input('项目日报');
      await pause();
      button('保存共享规则').click();
      await pause();

      assert.deepEqual(names(), rules.slice(-21, -1).map(rule => rule.name));
      const lastRead = m.calls.filter(call => call.url.includes('/sharing-policies?')).at(-1);
      const query = new URL(lastRead.url, 'http://local').searchParams;
      assert.equal(query.get('q'), '研发');
      assert.equal(query.get('page'), String(lastPage - 1));
      assert.equal(m.calls.filter(call => call.init.method === 'PUT').length, 1);
    } finally { await m.cleanup(); }
  });
}

test('Uncertain sharing save keeps the modal draft locked through failed reconciliation', async () => {
  let reads = 0;
  const m = await mount((url, init) => {
    if (init.method === 'PUT') return Response.json({ error: { message: 'timeout' } }, { status: 503 });
    if (url.includes('/sharing-policies?') && ++reads === 2) throw new Error('offline');
  });
  try {
    button('编辑').click();
    await pause();
    input('保留草稿');
    await pause();
    button('保存共享规则').click();
    await pause();

    for (const attempt of [1, 2]) {
      const reload = button('重新读取并核对策略');
      assert.ok(reload?.closest('.n-modal'), 'the retry action must be reachable inside the modal');
      reload.click();
      await pause();
      button('放弃修改').click();
      await pause();
      assert.equal(reads, attempt + 1);
      if (attempt === 1) {
        assert.match(document.body.textContent, /offline/);
        assert.equal(document.querySelector('input[placeholder="例如：研发排查按需读取客服群历史"]').value, '保留草稿');
        assert.equal(button('保存共享规则').disabled, true);
        assert.equal(button('+ 新建共享规则').disabled, true);
      }
    }

    assert.equal(button('重新读取并核对策略'), undefined);
    assert.equal(button('+ 新建共享规则').disabled, false);
    assert.equal(m.calls.filter(c => c.init.method === 'PUT').length, 1);
  } finally {
    await m.cleanup();
  }
});

test('Public group history shows the audience and saves a versioned scope without removing rules',async()=>{
  let sharing={mode:'public',version:4};
  const m=await mount((url,init,body)=>{
    if(url.includes('/sharing-policies?'))return Response.json({sharing,items:[policy],total:1});
    if(url.endsWith('/sharing-mode')) {
      sharing={mode:body.mode,version:5};
      return Response.json(sharing);
    }
  });
  try {
    assert.match(document.body.textContent,/私聊内容始终隔离/);
    assert.equal(button('编辑'),undefined);
    const radio=[...document.querySelectorAll('.n-radio')].find(el=>el.textContent.includes('自定义共享'));
    radio.click();await pause();
    assert.equal(m.calls.filter(c=>c.init.method==='PUT').length,0);
    button('保存修改').click();await pause();await pause();
    const write=m.calls.find(c=>c.init.method==='PUT');
    assert.deepEqual(write.body,{mode:'custom',version:4});
    assert.equal(write.init.headers.get('X-CSRF-Protection'),'1');
    assert.ok(button('编辑'));
    assert.equal(m.calls.filter(c=>c.init.method==='DELETE').length,0);
  } finally {await m.cleanup()}
});
