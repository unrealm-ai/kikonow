import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {Window} from 'happy-dom';
import {parse,compileScript} from '@vue/compiler-sfc';
import esbuild from 'esbuild';
const window=new Window({url:'http://127.0.0.1:5173/'});
for(const name of ['window','document','navigator','location','HTMLElement','Element','SVGElement','Node','Text','Comment','Image','InputEvent','MouseEvent','KeyboardEvent','HTMLInputElement','Document','MutationObserver','ResizeObserver','getComputedStyle','requestAnimationFrame','cancelAnimationFrame']){
 if(name==='window')globalThis.window=window;else if(window[name]!==undefined)Object.defineProperty(globalThis,name,{configurable:true,writable:true,value:typeof window[name]==='function'&&['getComputedStyle','requestAnimationFrame','cancelAnimationFrame'].includes(name)?window[name].bind(window):window[name]});
}
const built=await esbuild.build({stdin:{contents:"export {default as MyCreditsView} from './src/direction2/views/MyCreditsView.vue'; export {default as SettingsView} from './src/direction2/views/SettingsView.vue'; export {default as AuthView} from './src/direction2/views/AuthView.vue'; export {default as InvitationView} from './src/direction2/views/InvitationView.vue'; export {default as ReferralInvite} from './src/direction2/views/ReferralInvite.vue'; export {createApp,h,nextTick} from 'vue'; export {NMessageProvider} from 'naive-ui';",resolveDir:process.cwd(),loader:'ts'},bundle:true,write:false,format:'esm',platform:'node',define:{'import.meta.env.VITE_PLATFORM_REAL':'true','import.meta.env.DEV':'false'},plugins:[{name:'vue-test',setup(build){build.onLoad({filter:/\.vue$/},async({path})=>{const source=await fs.readFile(path,'utf8');const {descriptor}=parse(source);return {contents:compileScript(descriptor,{id:path,inlineTemplate:true}).content,loader:'ts'};});}}]});
const {MyCreditsView,SettingsView,AuthView,InvitationView,ReferralInvite,createApp,h,NMessageProvider,nextTick}=await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);
async function render(inspection){
 globalThis.fetch=async()=>Response.json(inspection);
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(InvitationView,{token:'test-only',user:null})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 await new Promise(resolve=>setTimeout(resolve,30));await nextTick();
 const text=host.textContent;app.unmount();host.remove();return text;
}
test('Invitation component: revoked link renders inviter contact, not a generic 404',async()=>{
 const text=await render({status:'revoked',contact_email:'inviter@example.test'});assert.match(text,/邀请链接已失效/);assert.match(text,/inviter@example.test/);assert.doesNotMatch(text,/404/);
});
test('Invitation component: unknown link does not invent contact email',async()=>{
 const text=await render({status:'unknown'});assert.match(text,/请联系邀请人获取新的邀请链接/);assert.doesNotMatch(text,/@/);
});
test('Invitation component: valid link requires login before acceptance',async()=>{
 const text=await render({status:'valid',workspace_name:'Test Team',email_masked:'m***@example.test'});assert.match(text,/Test Team/);assert.match(text,/登录或注册后加入/);
});
async function renderAuth(config,tab='register',extra={}) {
 globalThis.fetch=async()=>Response.json(config);
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(AuthView,{initialTab:tab,...extra})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 await new Promise(resolve=>setTimeout(resolve,40));await nextTick();
 const text=host.textContent;app.unmount();host.remove();return text;
}
test('Password-only registration shows required password and no code request',async()=>{
 const text=await renderAuth({password_registration_enabled:true,email_code_enabled:false,registration_verification_required:false});
 assert.match(text,/设置密码/);assert.doesNotMatch(text,/设置密码（可选）|发送验证码|邮箱验证码/);
});
test('SMTP mode retains code registration with required password, password login is default',async()=>{
 const text=await renderAuth({password_registration_enabled:false,email_code_enabled:true,registration_verification_required:true});
 assert.match(text,/邮箱验证码/);assert.match(text,/设置密码/);assert.doesNotMatch(text,/设置密码（可选）/);
 const login=await renderAuth({password_registration_enabled:true,email_code_enabled:false,registration_verification_required:false},'login');
 assert.match(login,/登录密码/);assert.doesNotMatch(login,/使用邮箱验证码登录|忘记密码？/);
 assert.match(login,/KIKO\s*企业级AI员工云平台/);
});
test('SMTP code registration requires a valid 8-72 byte password before submitting',async()=>{
 const requests=[];
 const sessions=[];
 globalThis.fetch=async(url,init)=>{
  if(url==='/api/v1/auth/options') return Response.json({password_registration_enabled:false,email_code_enabled:true,registration_verification_required:true});
  if(url==='/api/v1/auth/email-codes') return Response.json({challenge_id:'ch-reg',expires_at:new Date(Date.now()+300000).toISOString(),resend_after:60});
  if(url==='/api/v1/auth/registrations'){
   const body=JSON.parse(init.body);
   requests.push(body);
   return Response.json({user:{id:'u-otp',email:body.email,name:body.name,email_verified:true}},{status:201});
  }
  return Response.json({});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(AuthView,{initialTab:'register',onAuthenticated:s=>sessions.push(s)})})});
 app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 const tick=async()=>{await new Promise(r=>setTimeout(r,45));await nextTick();};
 try{
  await tick();
  const form=host.querySelector('form#kiko-register-form');assert.ok(form);
  assert.match(form.textContent,/设置密码/);assert.doesNotMatch(form.textContent,/设置密码（可选）/);
  const edit=(selector,value)=>{const el=form.querySelector(selector);assert.ok(el);el.value=value;el.dispatchEvent(new window.Event('input',{bubbles:true}));};
  edit('input#kiko-register-name','Alice');
  edit('input#kiko-register-email','alice@example.test');
  await tick();
  form.querySelector('button.send-code-btn').click();
  await tick();
  edit('input#kiko-register-otp','123456');
  await nextTick();
  // Empty password must be rejected without calling /api/v1/auth/registrations.
  form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
  await tick();
  assert.equal(requests.length,0);
  assert.match(form.textContent,/请设置登录密码/);
  assert.doesNotMatch(form.textContent,/密码需要 8–72 个 UTF-8 字节/);
  // Short password (<8 bytes) must be rejected without calling /api/v1/auth/registrations.
  edit('input#kiko-register-password','1234567');
  form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
  await tick();
  assert.equal(requests.length,0);
  assert.match(form.textContent,/密码需要 8–72 个 UTF-8 字节/);
  // Valid 8-byte password submits with code + challenge_id + password.
  edit('input#kiko-register-password','Pass1234');
  form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
  await tick();
  assert.equal(requests.length,1);
  assert.deepEqual(requests[0],{email:'alice@example.test',name:'Alice',code:'123456',method:'code',password:'Pass1234',challenge_id:'ch-reg'});
  assert.equal(sessions.length,1);
 }finally{app.unmount();host.remove();}
});
test('Invalid and overlong email blocks registration, password login and code delivery requests',async()=>{
 for (const tab of ['login','register']) {
  for (const email of ['not-an-email', `${'x'.repeat(250)}@example.test`]) {
   const requests=[];
   globalThis.fetch=async(url)=>{requests.push(url);return Response.json({password_registration_enabled:true,email_code_enabled:true,registration_verification_required:false});};
   const host=document.createElement('div');document.body.appendChild(host);
   const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(AuthView,{initialTab:tab})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
   await new Promise(resolve=>setTimeout(resolve,40));await nextTick();
   const form=host.querySelector('form');assert.ok(form);
   for(const input of form.querySelectorAll('input')) {
    input.value=input.type==='email'?email:input.type==='password'?'Password12345':'Test User';
    input.dispatchEvent(new window.Event('input',{bubbles:true}));
   }
   await nextTick();form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
   await new Promise(resolve=>setTimeout(resolve,40));await nextTick();
   assert.deepEqual(requests.filter(url => url !== '/api/v1/site'),['/api/v1/auth/options']);
   assert.match(host.textContent,/格式正确的邮箱/);
   if(tab==='login') {
    [...host.querySelectorAll('button')].find(b=>b.textContent.includes('使用邮箱验证码登录')).click();
    await nextTick();
    const input=host.querySelector('input[type=email]');input.value=email;input.dispatchEvent(new window.Event('input',{bubbles:true}));await nextTick();
    const send=[...host.querySelectorAll('button')].find(b=>b.textContent.includes('发送验证码'));assert.ok(send);send.click();
    await new Promise(resolve=>setTimeout(resolve,30));
    assert.deepEqual(requests.filter(url => url !== '/api/v1/site'),['/api/v1/auth/options']);
    assert.match(host.textContent,/请先输入格式正确的邮箱地址/);
   }
   app.unmount();host.remove();
  }
 }
});
test('Reusable link auto-accepts logged-in unverified user and selects accepted workspace',async()=>{
 const calls=[],completed=[];
 globalThis.fetch=async(url)=>{calls.push(url);return Response.json(url.endsWith('/accept')?{workspace_id:'joined-space',role:'member'}:{status:'valid',kind:'link',workspace_name:'Team'});};
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(InvitationView,{token:'test-token',user:{id:'u',email:'u@example.test',emailVerified:false},onCompleted:id=>completed.push(id)})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 await new Promise(r=>setTimeout(r,60));await nextTick();
 assert.equal(calls.filter(url=>url.endsWith('/accept')).length,1);assert.deepEqual(completed,['joined-space']);
 app.unmount();host.remove();
});
test('Invitation acceptance failure retains signed-in state and personal workspace exit',async()=>{
 const completed=[];
 globalThis.fetch=async(url)=>url.endsWith('/accept')?Response.json({error:{code:'invitation_expired',message:'邀请已过期'}},{status:410}):Response.json({status:'valid',kind:'link',workspace_name:'Team'});
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(InvitationView,{token:'test-token',user:{id:'u',email:'u@example.test'},onCompleted:id=>completed.push(id)})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 await new Promise(r=>setTimeout(r,60));await nextTick();
 assert.match(host.textContent,/账号已登录/);assert.match(host.textContent,/邀请已过期/);assert.match(host.textContent,/进入自己的工作区/);assert.deepEqual(completed,[]);
 assert.doesNotMatch(host.textContent,/注册失败/);app.unmount();host.remove();
});
test('Workspace invite defaults to reusable member link for seven days without email',async()=>{
 const writes=[];
 globalThis.fetch=async(url,init)=>{
  if(init.method==='POST'){writes.push(JSON.parse(init.body));return Response.json({id:'i',kind:'link',link:'https://example.test/?invitation_token=test-only'});}
  if(url.includes('/members?')||url.includes('/invitations?'))return Response.json({items:[],total:0});
  return Response.json({id:'w',name:'Workspace',role:'owner',version:1});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:'u'},initialTab:'members'})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 await new Promise(r=>setTimeout(r,50));await nextTick();
 [...host.querySelectorAll('button')].find(b=>b.textContent.includes('邀请成员')).click();await new Promise(r=>setTimeout(r,40));await nextTick();
 const generate=[...document.querySelectorAll('button')].find(b=>b.textContent.includes('生成邀请链接'));assert.ok(generate);generate.click();
 await new Promise(r=>setTimeout(r,40));
 assert.deepEqual(writes,[{kind:'link',role:'member',expires_in_days:7}]);
 app.unmount();host.remove();
});
test('Email invite option follows mail capability and fails closed; historical email stays visible',async()=>{
 for(const capability of [false,true,'error']) {
  globalThis.fetch=async(url)=>{
   if(url.endsWith('/auth/options')) return capability==='error'?Response.json({error:{code:'unavailable',message:'unavailable'}},{status:503}):Response.json({email_code_enabled:capability});
   if(url.includes('/invitations?'))return Response.json({items:[{id:'old',kind:'email',email:'history@example.test',delivery_status:'failed',status:'pending',role:'member',expires_at:'2030-01-01'}],total:1});
   if(url.includes('/members?'))return Response.json({items:[],total:0});
   return Response.json({id:'w',name:'Workspace',role:'owner',version:1});
  };
  const host=document.createElement('div');document.body.appendChild(host);
  const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:'u'},initialTab:'members'})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
  await new Promise(r=>setTimeout(r,50));await nextTick();
  assert.match(host.textContent,/history@example.test/);assert.match(host.textContent,/撤销/);assert.match(host.textContent,/发送失败/);
  if(capability===true)assert.match(host.textContent,/重试发送/);else {assert.doesNotMatch(host.textContent,/重试发送/);assert.match(host.textContent,/邮件未启用/);}
  [...host.querySelectorAll('button')].find(b=>b.textContent.includes('邀请成员')).click();await new Promise(r=>setTimeout(r,40));await nextTick();
  const modal=document.querySelector('.n-modal');
  assert.match(modal.textContent,/通用链接/);
  assert.equal(!!modal.querySelector('textarea'),capability===true);
  if (capability===true) assert.match(modal.textContent,/受邀邮箱/);
  app.unmount();host.remove();await new Promise(r=>setTimeout(r,30));
 }
});
test('Email invitation safely resets password then logs in before retrying same token',async()=>{
 const calls=[],completed=[];let verified=false,invalidated=0;
 globalThis.fetch=async(url,init)=>{calls.push({url,body:init.body?JSON.parse(init.body):null});
  if(url.endsWith('/auth/options'))return Response.json({password_registration_enabled:true,email_code_enabled:true,registration_verification_required:false});
  if(url.endsWith('/email-codes'))return Response.json({challenge_id:'reset-challenge',expires_at:new Date(Date.now()+300000).toISOString(),resend_after:60});
  if(url.endsWith('/password-reset')){verified=true;return new Response(null,{status:204});}
  if(url.endsWith('/auth/sessions'))return Response.json({user:{id:'u',email:'u@example.test',name:'User',email_verified:true}});
  if(url.endsWith('/accept'))return verified?Response.json({workspace_id:'joined'}):Response.json({error:{code:'email_verification_required',message:'verify'}},{status:403});
  return Response.json({status:'valid',kind:'email',email_masked:'u***@example.test'});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(InvitationView,{token:'kept-token',user:{id:'u',email:'u@example.test',emailVerified:false},onSessionInvalidated:()=>invalidated++,onCompleted:id=>completed.push(id)})})});app.mount(host);
 const tick=async()=>{await new Promise(r=>setTimeout(r,50));await nextTick();};await tick();
 [...host.querySelectorAll('button')].find(b=>b.textContent==='验证邮箱').click();await tick();
 assert.equal(host.querySelector('input[type=email]').value,'u@example.test');
 [...host.querySelectorAll('button')].find(b=>b.textContent.includes('发送验证码')).click();await tick();
 for(const input of host.querySelectorAll('input')) {if(input.type==='email')continue; input.value=input.type==='password'?'NewPassword12345':'123456';input.dispatchEvent(new window.Event('input',{bubbles:true}));}
 await nextTick();host.querySelector('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await tick();
 assert.equal(invalidated,1);assert.match(host.textContent,/密码重置成功/);assert.equal(calls.filter(c=>c.url.endsWith('/accept')).length,1);
 const password=host.querySelector('input[type=password]');password.value='NewPassword12345';password.dispatchEvent(new window.Event('input',{bubbles:true}));await nextTick();
 host.querySelector('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));await tick();
 assert.deepEqual(completed,['joined']);assert.equal(calls.filter(c=>c.url==='/api/v1/invitations/kept-token/accept').length,2);
 app.unmount();host.remove();
});
test('Email invitation registration prefers OTP when mail is available without changing global policy',async()=>{
 const text=await renderAuth({password_registration_enabled:true,email_code_enabled:true,registration_verification_required:false},'register',{preferCodeRegistration:true});
 assert.match(text,/邮箱验证码/);assert.match(text,/设置密码/);assert.doesNotMatch(text,/设置密码（可选）/);
});
test('Unknown delivery warns about duplicate email and retries same invitation explicitly',async()=>{
 const writes=[];
 globalThis.fetch=async(url,init)=>{
  if(init.method==='POST'){writes.push({url,body:JSON.parse(init.body)});return Response.json({id:'i',kind:'email',delivery_status:'pending'});}
  if(url.endsWith('/auth/options'))return Response.json({email_code_enabled:true});
  if(url.includes('/members?'))return Response.json({items:[],total:0});
  if(url.includes('/invitations?'))return Response.json({items:[{id:'i',kind:'email',email:'u@example.test',role:'member',status:'pending',expires_at:'2030-01-01',delivery_status:'unknown'}],total:1});
  return Response.json({id:'w',name:'Workspace',role:'owner',version:1});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:'u'},initialTab:'members'})})});app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 await new Promise(r=>setTimeout(r,50));await nextTick();
 [...host.querySelectorAll('button')].find(b=>b.textContent==='重试发送').click();await new Promise(r=>setTimeout(r,40));await nextTick();
 assert.match(document.body.textContent,/可能产生重复邮件/);assert.equal(writes.length,0);
 [...document.querySelectorAll('button')].find(b=>b.textContent==='确认重试').click();await new Promise(r=>setTimeout(r,40));
 assert.deepEqual(writes,[{url:'/api/v1/workspaces/w/invitations/i/retry-delivery',body:{acknowledge_possible_duplicate:true}}]);
 app.unmount();host.remove();
});
test('Original settings has two tabs and preserves the draft on a version conflict', async()=>{
 const writes=[],names=[]; let cachedVersion=1;
 globalThis.fetch=async(url,init)=>{
   if(init.method==='PATCH'){
     writes.push(JSON.parse(init.body));
     if(writes.length===1){cachedVersion=2;return Response.json({error:{code:'version_conflict',message:'配置已更新'}},{status:409});}
     return Response.json({id:'w',name:'我编辑的名称',description:'',role:'owner',version:3});
   }
   assert.equal(url,'/api/v1/workspaces/w');
   return Response.json({id:'w',name:cachedVersion===1?'原名称':'并发编辑',description:'',role:'owner',version:cachedVersion});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:'owner'},onRenamed:v=>names.push(v.name)})})});
 let guard;app.provide('d2DraftGuard',{register(v){guard=v},unregister(){}});app.mount(host);
 await new Promise(r=>setTimeout(r,60));
 assert.doesNotMatch(host.textContent,/系统状态监控|全局抄送通知群/);
 const name=host.querySelector('input[placeholder="输入工作区名称"]');
 name.value='我编辑的名称';name.dispatchEvent(new window.Event('input',{bubbles:true}));await nextTick();
 assert.ok(guard.hasUnsaved());assert.equal(await guard.save(),false);await nextTick();
 assert.equal(name.value,'我编辑的名称');assert.match(host.textContent,/并发编辑/);
 assert.equal(await guard.save(),true);assert.deepEqual(writes.map(w=>w.version),[1,2]);assert.deepEqual(names,['我编辑的名称']);
 app.unmount();host.remove();
});

test('Optional recipient field sends one shared invitation and retains its link when the list refresh fails',async()=>{
 const writes=[];
 globalThis.fetch=async(url,init)=>{
   if(init.method==='POST'){writes.push(JSON.parse(init.body));return Response.json({id:'i',kind:'email',delivery_status:'pending',link:'https://example.test/shared'});}
   if(url.endsWith('/auth/options'))return Response.json({email_code_enabled:true});
   if(url.includes('/invitations?') && writes.length)return Response.json({error:{message:'刷新失败'}},{status:503});
   if(url.includes('/members?') || url.includes('/invitations?'))return Response.json({items:[],total:0});
   return Response.json({id:'w',name:'Team',role:'owner',version:1});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:'o'},initialTab:'members'})})});
 app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 const tick=()=>new Promise(r=>setTimeout(r,60));await tick();
 [...host.querySelectorAll('button')].find(b=>b.textContent.includes('邀请成员')).click();await tick();
 const input=document.querySelector('.n-modal textarea');input.value='Alice@example.test，bob@example.test\n alice@example.test';
 input.dispatchEvent(new window.Event('input',{bubbles:true}));await tick();
 [...document.querySelectorAll('button')].find(b=>b.textContent.includes('生成邀请链接')).click();await tick();
 assert.deepEqual(writes,[{kind:'email',role:'member',emails:['alice@example.test','bob@example.test'],expires_in_days:7}]);
 assert.equal(document.querySelector('.n-modal input[readonly]').value,'https://example.test/shared');
 assert.match(host.textContent,/刷新失败/);assert.doesNotMatch(host.textContent,/alice@example.test/);
 app.unmount();host.remove();
});


for (const list of ['members', 'invitations']) {
  test(`workspace ${list} never show the previous page's actions during a slow or failed page change`, async () => {
    const pending = Promise.withResolvers();
    const pages = [], writes = [];
    const row = n => ({
      id: String(n), email: `person${n}@example.test`, role: 'member',
      ...(list === 'members'
        ? {name: 'Member ' + n, status: 'active', version: 1, joined_at: '2026-11-19T12:00:00Z'}
        : {kind: 'email', status: 'pending', delivery_status: 'failed', expires_at: '2030-01-01'}),
    });
    globalThis.fetch = async (url, init) => {
      if (init.method && init.method !== 'GET') writes.push(url);
      if (url.endsWith('/auth/options')) return Response.json({email_code_enabled:true});
      if (url.includes('/' + list + '?')) {
        const page = Number(new URL(url, window.location.href).searchParams.get('page'));
        pages.push(page);
        if (page === 1) return Response.json({items:Array.from({length:20}, (_, i) => row(i + 1)), total:21});
        if (pages.length === 2) return pending.promise;
        return Response.json({items:[row(21)], total:21});
      }
      if (url.includes('/members?') || url.includes('/invitations?')) return Response.json({items:[],total:0});
      return Response.json({id:'w',name:'Team',role:'owner',version:1});
    };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const app = createApp({render: () => h(NMessageProvider, null, {
      default: () => h(SettingsView, {workspaceId:'w', user:{id:'owner'}, initialTab:'members'}),
    })});
    app.provide('d2DraftGuard', {register(){}, unregister(){}});
    const tick = () => new Promise(resolve => setTimeout(resolve, 50));
    app.mount(host);
    try {
      await tick();
      const table = [...host.querySelectorAll('table')].find(el => el.textContent.includes('person1@example.test'));
      assert.ok(table.querySelector('tbody button'));
      [...host.querySelectorAll('.n-pagination-item')].find(el => el.textContent.trim() === '2').click();
      await nextTick();
      const actionsWhileLoading = table.querySelectorAll('tbody button').length;
      pending.resolve(Response.json({error:{message:'Page unavailable'}}, {status:503}));
      await tick();
      assert.match(host.textContent, /Page unavailable/);
      assert.equal(actionsWhileLoading, 0);
      assert.ok(!table.querySelector('tbody button'));
      assert.doesNotMatch(table.textContent, /person1@example/);
      [...host.querySelectorAll('button')].find(el => el.textContent.trim() === '重试').click();
      await tick();
      assert.deepEqual(pages, [1, 2, 2]);
      assert.match(table.textContent, /person21@example/);
      assert.ok(table.querySelector('tbody button'));
      assert.doesNotMatch(host.textContent, /Page unavailable/);
      assert.deepEqual(writes, []);
    } finally { app.unmount(); host.remove(); }
  });
}

test('Member controls follow actor role and combined changes use one versioned PATCH',async()=>{
 const records=[
   {id:'owner',role:'owner',name:'Owner'}, {id:'admin',role:'admin',name:'Admin'}, {id:'member',role:'member',name:'Member'}
 ].map(row=>({...row,email:row.id+'@example.test',status:'active',version:4,joined_at:'2026-11-19T12:00:00Z'}));
 const tick=()=>new Promise(r=>setTimeout(r,50));
 for(const role of ['member','admin','owner']){
   const writes=[];
   globalThis.fetch=async(url,init)=>{
     if(init.method==='PATCH'){
       const changes=JSON.parse(init.body);writes.push(changes);
       return Response.json({...records[2],...changes,version:5});
     }
     if(url.includes('/members?'))return Response.json({items:records,total:records.length});
     if(url.includes('/invitations?')){assert.notEqual(role,'member');return Response.json({items:[],total:0});}
     if(url.endsWith('/auth/options'))return Response.json({email_code_enabled:false});
     return Response.json({id:'w',name:'Team',role,version:1});
   };
   const host=document.createElement('div');document.body.appendChild(host);
   const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:role},initialTab:'members'})})});
   app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);await tick();
   const rows=[...host.querySelector('table').querySelectorAll('tbody tr')];
   assert.equal(rows[0].querySelector('button'),null);
   assert.equal(!!rows[1].querySelector('button'),role==='owner');
   assert.equal(!!rows[2].querySelector('button'),role!=='member');
   if(role==='owner'){
     rows[2].querySelector('button').click();await tick();
     document.querySelector('.n-modal .n-base-selection').dispatchEvent(new window.MouseEvent('click',{bubbles:true}));await tick();
     [...document.querySelectorAll('.n-base-select-option')].find(el=>el.textContent.includes('管理员')).click();await tick();
     [...document.querySelectorAll('.n-modal button')].find(el=>el.textContent.includes('确认执行')).click();await tick();
     assert.deepEqual(writes,[{version:4,role:'admin',status:'disabled'}]);
   }
   app.unmount();host.remove();await tick();
 }
});

test('Invitation link copy button selects modal input and falls back to execCommand when clipboard API rejects', async t => {
 const inviteUrl='https://example.test/?invitation_token=fallback-copy-test';
 const originalClipboard=Object.getOwnPropertyDescriptor(navigator,'clipboard');
 Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async()=>{throw new Error('denied');}}});
 t.after(()=>{if(originalClipboard)Object.defineProperty(navigator,'clipboard',originalClipboard);else delete navigator.clipboard;});
 let copiedText='';
 const originalCommand=Object.getOwnPropertyDescriptor(document,'execCommand');
 Object.defineProperty(document,'execCommand',{configurable:true,value:command=>{
  assert.equal(command,'copy');
  const active=document.activeElement;
  assert.ok(active instanceof HTMLInputElement);
  copiedText=active.value.slice(active.selectionStart,active.selectionEnd);
  return true;
 }});
 t.after(()=>{if(originalCommand)Object.defineProperty(document,'execCommand',originalCommand);else delete document.execCommand;});
 globalThis.fetch=async(url,init)=>{
  if(init.method==='POST')return Response.json({id:'i',kind:'link',link:inviteUrl});
  if(url.includes('/members?')||url.includes('/invitations?'))return Response.json({items:[],total:0});
  return Response.json({id:'w',name:'Workspace',role:'owner',version:1});
 };
 const host=document.createElement('div');document.body.appendChild(host);
 const app=createApp({render:()=>h(NMessageProvider,null,{default:()=>h(SettingsView,{workspaceId:'w',user:{id:'u'},initialTab:'members'})})});
 app.provide('d2DraftGuard',{register(){},unregister(){}});app.mount(host);
 try{
  await new Promise(r=>setTimeout(r,50));await nextTick();
  [...host.querySelectorAll('button')].find(b=>b.textContent.includes('邀请成员')).click();
  await new Promise(r=>setTimeout(r,40));await nextTick();
  [...document.querySelectorAll('button')].find(b=>b.textContent.includes('生成邀请链接')).click();
  await new Promise(r=>setTimeout(r,40));await nextTick();
  const readonlyInput=document.querySelector('.n-modal input[readonly]');
  assert.ok(readonlyInput);
  assert.equal(readonlyInput.value,inviteUrl);
  const copyBtn=[...document.querySelectorAll('.n-modal button')].find(b=>b.textContent.trim()==='复制链接');
  assert.ok(copyBtn);
  copyBtn.click();
  await new Promise(r=>setTimeout(r,40));await nextTick();
  assert.equal(copiedText,inviteUrl);
  assert.equal(document.activeElement,readonlyInput);
  assert.equal(copyBtn.textContent.trim(),'已复制');
 }finally{app.unmount();host.remove();await new Promise(r=>setTimeout(r,30));}
});

test.after(()=>window.happyDOM.close());

test('Password login shows the automatically issued email code field only after correct credentials', async () => {
  const requests = [], sessions = [];
  const email = 'legacy@example.test', password = 'legacy-password';
  globalThis.fetch = async (url, init) => {
    if (url.endsWith('/auth/options')) return Response.json({email_code_enabled:true, registration_verification_required:true});
    assert.equal(url,'/api/v1/auth/sessions');
    const body = JSON.parse(init.body);
    requests.push(body);
    if (body.password !== password) return Response.json({error:{code:'invalid_credentials',message:'邮箱或密码错误'}},{status:401});
    if (!body.code) return Response.json({challenge_id:'verify-id',expires_at:new Date(Date.now()+300000).toISOString(),resend_after:60},{status:202});
    if (body.code !== '042681') return Response.json({error:{code:'invalid_code',message:'验证码错误'}},{status:400});
    return Response.json({user:{id:'legacy',email,name:'Legacy',email_verified:true}});
  };
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({render:()=>h(NMessageProvider,null,{default:()=>h(AuthView,{onAuthenticated:session=>sessions.push(session)})})});
  const tick = async () => { await new Promise(r=>setTimeout(r,50)); await nextTick(); };
  const input = (selector, value) => {
    const node = host.querySelector(selector);
    assert.ok(node,selector);
    node.value = value;
    node.dispatchEvent(new window.Event('input',{bubbles:true}));
  };
  const submit = async () => {
    await nextTick();
    host.querySelector('form').dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
    await tick();
  };
  app.mount(host);
  try {
    await tick();
    input('input[type=email]',email);
    input('input[type=password]','wrong-password');
    await submit();
    assert.match(host.textContent,/邮箱或密码错误/);
    assert.equal(host.querySelector('[autocomplete=one-time-code]'),null);
    input('input[type=password]',password);
    await submit();
    assert.ok(host.querySelector('[autocomplete=one-time-code]'));
    assert.doesNotMatch(host.textContent,/邮箱或密码错误|邮箱尚未验证/);
    assert.deepEqual(requests[1],{email,password,method:'password'});
    assert.equal(sessions.length,0);
    input('[autocomplete=one-time-code]','000000');
    await submit();
    assert.match(host.textContent,/验证码错误/);
    assert.equal(sessions.length,0);
    input('[autocomplete=one-time-code]','042681');
    await submit();
    assert.deepEqual(requests.at(-1),{email,password,code:'042681',challenge_id:'verify-id',method:'password'});
    assert.equal(sessions.length,1);
    assert.equal(sessions[0].user.emailVerified,true);
  } finally {
    app.unmount();
    host.remove();
  }
});

for (const [tab, endpoint] of [['积分流水', '/credit-ledger'], ['模型调用', '/model-usage']]) {
  test(`My credits ${tab} keeps the applied filters for pagination until the user applies new ones`, async t => {
    const queries = [];
    let finishOldPage;
    const original = new Date('2026-01-01T00:00:00').toISOString();
    const changed = new Date('2026-02-01T00:00:00').toISOString();
    t.mock.method(globalThis, 'fetch', async url => {
      const {pathname, searchParams: query} = new URL(url, window.location.origin);
      if (pathname.endsWith('/credit-wallet')) return Response.json({balance:'100'});
      if (query.has('limit') || !pathname.endsWith(endpoint)) return Response.json({items:[], next_cursor:''});
      queries.push(Object.fromEntries(query));
      const cursor = query.get('cursor');
      if (cursor && query.get('from') !== original) {
        return Response.json({error:{code:'invalid_cursor', message:'账单游标无效'}}, {status:400});
      }
      const id = cursor || (query.get('from') === changed ? 'filtered' : 'first');
      const usage = {
        id, agent_id:'a', agent_name:id, model_id:'m', price_snapshot:{model_name:'Test'},
        status:'settled', started_at:'2026-02-02T00:00:00Z', charge:'1'
      };
      const entry = {id, kind:'model_charge', amount:'-1', balance_after:'100', created_at:usage.started_at, usage};
      const items = [endpoint === '/credit-ledger' ? entry : usage];
      if (cursor === 'last') return new Promise(resolve => {
        finishOldPage = () => resolve(Response.json({items, next_cursor:''}));
      });
      return Response.json({items, next_cursor:cursor ? 'last' : 'more'});
    });
    const host = document.createElement('div');
    document.body.appendChild(host);
    const app = createApp(MyCreditsView, {accountId:'account'});
    const wait = async () => { await new Promise(resolve => setImmediate(resolve)); await nextTick(); };
    const click = async label => {
      [...host.querySelectorAll('button')].find(b => b.textContent.trim() === label).click();
      await wait();
    };
    try {
      app.mount(host);
      await wait();
      await click(tab);
      const start = host.querySelector('input[type=date]');
      start.value = '2026-01-01';
      start.dispatchEvent(new window.Event('input', {bubbles:true}));
      await click('筛选');
      const applied = queries.at(-1);
      assert.equal(applied.from, original);
      start.value = '2026-02-01';
      start.dispatchEvent(new window.Event('input', {bubbles:true}));
      await click('加载更多');
      assert.deepEqual(queries.at(-1), {...applied, cursor:'more'});
      assert.equal(host.querySelectorAll('tbody tr').length, 2);
      assert.equal(start.value, '2026-02-01');
      await click('加载更多');
      assert.deepEqual(queries.at(-1), {...applied, cursor:'last'});
      await click('筛选');
      assert.deepEqual(queries.at(-1), {...applied, from:changed});
      finishOldPage();
      await wait();
      assert.equal(host.querySelectorAll('tbody tr').length, 1);
      assert.match(host.querySelector('tbody').textContent, /filtered/);
    } finally {
      app.unmount();
      host.remove();
    }
  });
}

test('referral reward trigger has a gift icon and reward badge and still opens the invitation dialog', async () => {
  const calls = [];
  let enabled = false;
  const code = 'caab2b4c-4c4a-45fe-8fc1-e26b2c715753';
  globalThis.fetch = async (url, init) => {
    assert.equal(url, '/api/v1/referrals/me');
    calls.push(init.method || 'GET');
    return Response.json({enabled, ...(init.method === 'POST' ? {code} : {})});
  };
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({render:()=>h(ReferralInvite)});
  const tick = async () => { await new Promise(resolve => setTimeout(resolve, 50)); await nextTick(); };
  app.mount(host);
  try {
    await tick();
    assert.equal(host.querySelector('.referral-trigger'), null);
    enabled = true;
    document.dispatchEvent(new window.Event('visibilitychange'));
    await tick();
    const trigger = host.querySelector('button[aria-label="邀请得积分"]');
    const iconWrap = trigger?.querySelector('.referral-trigger-icon');
    const iconSvg = iconWrap?.querySelector('svg');
    assert.ok(iconWrap);
    assert.ok(iconSvg, 'referral trigger should render an inline SVG gift icon');
    assert.equal(iconSvg.getAttribute('width'), '14');
    assert.equal(iconSvg.getAttribute('height'), '14');
    assert.equal(iconSvg.getAttribute('viewBox'), '0 0 24 24');
    assert.equal(iconSvg.getAttribute('fill'), 'none');
    assert.equal(iconSvg.getAttribute('stroke'), 'currentColor');
    assert.equal(iconSvg.getAttribute('aria-hidden'), 'true');
    assert.ok(iconSvg.querySelectorAll('path, rect').length >= 3, 'gift SVG should contain linear stroke primitives');
    assert.equal(iconWrap.textContent.trim(), '');
    assert.equal(trigger.textContent.includes('🎁'), false, 'referral trigger must not use emoji');
    assert.equal(trigger.querySelector('.referral-trigger-reward').textContent, '+100');
    trigger.click();
    await tick();
    assert.equal(trigger.getAttribute('aria-expanded'), 'true');
    assert.equal(document.querySelector('.referral-invite-dialog').style.width,'380px');
    assert.match(document.querySelector('.referral-invite-dialog').style.maxWidth,/100vw - 32px/);
    assert.equal(document.querySelector('[aria-label="你的邀请链接"]').value, new URL('/r/'+code, window.location.origin).href);
    assert.deepEqual(calls, ['GET', 'GET', 'POST']);
  } finally {
    app.unmount();
    host.remove();
  }
});

for (const timing of ['before', 'during']) {
  test(`referral refresh started ${timing} initial link creation cannot erase the new link`, async () => {
    const code = 'caab2b4c-4c4a-45fe-8fc1-e26b2c715753';
    const oldRead = Promise.withResolvers();
    const create = Promise.withResolvers();
    let reads = 0, writes = 0, created = false, enabled = true;
    globalThis.fetch = async (url, init) => {
      assert.equal(url, '/api/v1/referrals/me');
      if (init.method === 'POST') {
        writes++;
        return create.promise;
      }
      reads++;
      if (reads === 1) return Response.json({enabled});
      if (!created) return oldRead.promise;
      return Response.json(enabled ? {enabled, code} : {enabled});
    };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const app = createApp({render: () => h(ReferralInvite)});
    const tick = async () => { await new Promise(resolve => setTimeout(resolve, 50)); await nextTick(); };
    const refresh = () => document.dispatchEvent(new window.Event('visibilitychange'));
    app.mount(host);
    try {
      await tick();
      if (timing === 'before') refresh();
      host.querySelector('.referral-trigger').click();
      if (timing === 'during') refresh();
      assert.equal(writes, 1);
      created = true;
      create.resolve(Response.json({enabled, code}));
      await tick();
      const input = document.querySelector('.referral-copy textarea');
      const link = new URL('/r/' + code, window.location.origin).href;
      assert.equal(input.value, link);
      oldRead.resolve(Response.json({enabled:true}));
      await tick();
      assert.equal(input.value, link);
      assert.equal(document.querySelector('.referral-copy button').disabled, false);
      assert.equal(reads, 2);
      enabled = false;
      refresh();
      await tick();
      assert.ok(!host.querySelector('.referral-trigger'));
      assert.equal(writes, 1);
    } finally {
      app.unmount();
      host.remove();
    }
  });
}

test('registration code send shows only the countdown after success, while submit still validates the code', async () => {
  let shouldFail = true;
  const sent = [];
  globalThis.fetch = async (url, init) => {
    if (url === '/api/v1/auth/options') {
      return Response.json({email_code_enabled:true, registration_verification_required:true, password_registration_enabled:false});
    }
    assert.equal(url, '/api/v1/auth/email-codes');
    sent.push(JSON.parse(init.body));
    return shouldFail
      ? Response.json({error:{code:'email_delivery_failed',message:'邮件暂时发送失败'}},{status:503,headers:{'Retry-After':'1'}})
      : Response.json({challenge_id:'register-test',expires_at:new Date(Date.now()+300000).toISOString(),resend_after:60});
  };
  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp({render:()=>h(NMessageProvider,null,{default:()=>h(AuthView,{initialTab:'register'})})});
  const tick = async () => { await new Promise(resolve => setTimeout(resolve, 50)); await nextTick(); };
  app.mount(host);
  try {
    await tick();
    const form = host.querySelector('form');
    const send = form.querySelector('button.send-code-btn');
    const code = form.querySelector('[autocomplete=one-time-code]');
    const edit = (selector, text) => {
      const node = form.querySelector(selector);
      node.value = text;
      node.dispatchEvent(new window.Event('input', {bubbles:true}));
    };
    assert.equal(send.disabled,true);
    edit('[autocomplete=name]','Test');
    edit('[type=email]','new@example.test');
    await nextTick();
    code.focus();
    code.blur();
    await tick();
    assert.doesNotMatch(form.textContent,/注册必须填写邮箱验证码|请输入 6 位数字验证码/);
    form.dispatchEvent(new window.Event('submit',{bubbles:true,cancelable:true}));
    await tick();
    assert.match(form.textContent,/注册必须填写邮箱验证码/);
    assert.doesNotMatch(form.textContent,/请输入 6 位数字验证码/);
    send.click();
    await tick();
    assert.match(host.textContent,/邮件暂时发送失败/);
    assert.match(send.textContent,/1s 后重发/);
    assert.equal(send.disabled,true);
    for(let attempt=0;attempt<35 && send.disabled;attempt++) await tick();
    assert.equal(send.disabled,false);
    shouldFail = false;
    send.click();
    await tick();
    assert.match(send.textContent,/60s 后重发/);
    assert.equal(send.disabled,true);
    const notices = /验证码已发送|注册必须填写邮箱验证码|请输入 6 位数字验证码|邮件暂时发送失败/;
    // Naive UI leaves the cleared validation text mounted during its exit transition.
    for(let attempt=0;attempt<20 && notices.test(host.textContent);attempt++) await tick();
    assert.doesNotMatch(host.textContent,notices);
    assert.deepEqual(sent, Array(2).fill({email:'new@example.test',purpose:'register'}));
  } finally {
    app.unmount();
    host.remove();
  }
});

for (const purpose of ['register', 'login', 'reset_password', 'sms']) {
  test(`recipient changes isolate the ${purpose} code and resend delay, including late responses`, async () => {
    const sms = purpose === 'sms';
    const first = sms ? '13800138000' : 'first@example.test';
    const corrected = sms ? '13900139000' : 'corrected@example.test';
    const pending = Promise.withResolvers();
    const requests = [];
    globalThis.fetch = async (url, init) => {
      if (url === '/api/v1/site') return Response.json({legal_documents:[]});
      if (url === '/api/v1/auth/options') return Response.json({
        email_code_enabled:true, registration_verification_required:true, sms_code_enabled:sms,
      });
      assert.equal(url, sms ? '/api/v1/auth/sms-codes' : '/api/v1/auth/email-codes');
      requests.push(JSON.parse(init.body));
      return requests.length === 1 ? pending.promise : success();
    };
    function success() {
      return Response.json({challenge_id:'test', expires_at:new Date(Date.now()+300000).toISOString(), resend_after:60});
    }
    const host = document.createElement('div');
    document.body.appendChild(host);
    const props = {initialTab:purpose === 'register' ? 'register' : 'login'};
    if (purpose === 'reset_password') props.initialMethod = 'forgot';
    const app = createApp({render:()=>h(NMessageProvider,null,{default:()=>h(AuthView,props)})});
    const tick = async () => { await new Promise(resolve => setTimeout(resolve, 40)); await nextTick(); };
    app.mount(host);
    try {
      await tick();
      if (purpose === 'login') {
        [...host.querySelectorAll('button')].find(b => b.textContent.trim() === '使用邮箱验证码登录').click();
        await tick();
      }
      const recipient = host.querySelector(sms ? 'input[type=tel]' : 'input[type=email]');
      const code = host.querySelector('input[autocomplete=one-time-code]');
      const send = host.querySelector('.send-code-btn');
      const edit = async (field, value) => {
        field.value = value;
        field.dispatchEvent(new window.Event('input', {bubbles:true}));
        await nextTick();
      };
      await edit(recipient, first);
      send.click();
      await tick();
      assert.equal(requests.length, 1);
      if (purpose !== 'login') await edit(recipient, corrected);
      pending.resolve(purpose === 'reset_password' || purpose === 'login'
        ? Response.json({error:{code:'resend_too_soon',message:'Previous address only'}}, {status:429,headers:{'Retry-After':'60'}})
        : success());
      await tick();
      if (purpose === 'login') {
        assert.match(host.textContent, /Previous address only/);
        await edit(recipient, corrected);
      }
      assert.doesNotMatch(host.textContent, /Previous address only/);
      assert.equal(send.disabled, false);
      assert.equal(send.textContent.trim(), '发送验证码');
      await edit(recipient, first);
      assert.match(send.textContent, /s 后重发/);
      await edit(recipient, corrected);
      send.click();
      await tick();
      assert.deepEqual(requests[1], sms ? {phone:corrected,purpose:'auth'} : {email:corrected,purpose});
      await edit(code, '123456');
      await edit(recipient, sms ? '+86 ' + corrected : corrected.toUpperCase());
      assert.equal(code.value, '123456');
      assert.match(send.textContent, /s 后重发/);
      await edit(recipient, first);
      assert.equal(code.value, '');
      assert.equal(send.disabled, true);
    } finally {
      app.unmount();
      host.remove();
    }
  });
}

test('Fresh deployment initial_admin_setup defaults to register, respects explicit login tab, and follows backend admin result', async () => {
  const tick = async () => { await new Promise(r => setTimeout(r, 45)); await nextTick(); };

  // 1. Default route (no explicit initialTab) with initial_admin_setup: true opens register tab with banner and confirms admin role only when server grants it.
  for (const granted of [true, false]) {
    const sessions = [];
    globalThis.fetch = async (url, init) => {
      if (url === '/api/v1/auth/options') {
        return Response.json({
          password_registration_enabled: true,
          email_code_enabled: false,
          registration_verification_required: false,
          initial_admin_setup: true,
        });
      }
      assert.equal(url, '/api/v1/auth/registrations');
      assert.equal(init.method, 'POST');
      return Response.json({
        user: {
          id: granted ? 'u-admin' : 'u-member',
          name: 'Tester',
          email: 'tester@example.test',
          email_verified: false,
          is_platform_admin: granted,
          platform_admin_version: granted ? 2 : 1,
        },
      }, { status: 201 });
    };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const app = createApp({
      render: () => h(NMessageProvider, null, {
        default: () => h(AuthView, { onAuthenticated: session => sessions.push(session) }),
      }),
    });
    app.mount(host);
    try {
      await tick(); await tick();
      assert.match(host.textContent, /创建首个平台管理员账号/);
      assert.match(host.textContent, /首个成功注册的账号将自动成为平台管理员/);
      const form = [...host.querySelectorAll('form')].find(f => f.textContent.includes('创建账号并登录'));
      assert.ok(form);
      for (const input of form.querySelectorAll('input')) {
        input.value = input.type === 'email' ? 'tester@example.test' : input.type === 'password' ? 'StrongPass1234' : 'Tester';
        input.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      await nextTick();
      form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
      await tick(); await tick();
      assert.equal(sessions.length, 1);
      assert.equal(sessions[0].user.isPlatformAdmin, granted);
      if (granted) {
        assert.match(document.body.textContent, /已自动成为平台管理员/);
      } else {
        assert.doesNotMatch(document.body.textContent, /已自动成为平台管理员/);
      }
    } finally {
      app.unmount();
      host.remove();
      await tick();
    }
  }

  // 2. Explicit initialTab='login' stays on login tab while still displaying the first-deploy info alert.
  const explicitLogin = await renderAuth({
    password_registration_enabled: true,
    email_code_enabled: false,
    registration_verification_required: false,
    initial_admin_setup: true,
  }, 'login');
  assert.match(explicitLogin, /登录到工作区/);
  assert.match(explicitLogin, /首个成功注册的账号将自动成为平台管理员/);

  // 3. Initialized deployment stays on login tab without setup alert.
  const normalHost = document.createElement('div');
  document.body.appendChild(normalHost);
  globalThis.fetch = async () => Response.json({
    password_registration_enabled: true,
    email_code_enabled: false,
    registration_verification_required: false,
    initial_admin_setup: false,
  });
  const normalApp = createApp({ render: () => h(NMessageProvider, null, { default: () => h(AuthView) }) });
  normalApp.mount(normalHost);
  try {
    await tick();
    assert.match(normalHost.textContent, /登录到工作区/);
    assert.equal(normalHost.querySelector('.auth-subtitle'), null);
    assert.doesNotMatch(normalHost.textContent, /首次部署初始化/);
  } finally {
    normalApp.unmount();
    normalHost.remove();
    await tick();
  }
});

test('SMS auth defaults when sms_code_enabled is true, supports auto-register and switching to email, and stays hidden when disabled', async () => {
  const tick = async () => { await nextTick(); await new Promise(r => setTimeout(r, 30)); await nextTick(); };
  // 1. Disabled SMS keeps email password login default with no SMS controls.
  const disabledText = await renderAuth({
    password_registration_enabled: true,
    email_code_enabled: false,
    sms_code_enabled: false,
    registration_verification_required: false,
  }, 'login');
  assert.doesNotMatch(disabledText, /短信验证码/);
  assert.doesNotMatch(disabledText, /使用手机验证码登录/);

  // 2. Enabled SMS defaults to one-click SMS login/auto-register and forwards referral_code + created flag.
  for (const created of [true, false]) {
    const requests = [];
    const emitted = [];
    globalThis.fetch = async (url, init = {}) => {
      const body = init.body ? JSON.parse(init.body) : null;
      requests.push({ url, method: init.method || 'GET', body });
      if (url === '/api/v1/site') return Response.json({ legal_documents: [] });
      if (url === '/api/v1/auth/options') {
        return Response.json({
          password_registration_enabled: false,
          email_code_enabled: false,
          sms_code_enabled: true,
          registration_verification_required: true,
          initial_admin_setup: false,
        });
      }
      if (url === '/api/v1/auth/sms-codes') {
        return Response.json({ challenge_id: 'sms-ch-1', expires_at: new Date(Date.now() + 300000).toISOString(), resend_after: 60 });
      }
      if (url === '/api/v1/auth/sms-sessions') {
        return Response.json({
          user: { id: 'u-phone', name: '用户 8000', email: '', phone: '+8613800138000', email_verified: false, phone_verified: true },
          created,
        }, { status: created ? 201 : 200 });
      }
      throw new Error('Unexpected fetch ' + url);
    };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const app = createApp({
      render: () => h(NMessageProvider, null, {
        default: () => h(AuthView, {
          referralCode: 'ref-sms-1',
          onAuthenticated: (session, entry) => emitted.push({ session, entry }),
        }),
      }),
    });
    app.mount(host);
    try {
      await tick();
      assert.match(host.textContent, /\+86/);
      assert.match(host.textContent, /未注册的中国大陆手机号验证通过后将自动创建账号/);
      const phoneInput = host.querySelector('#kiko-sms-phone');
      const otpInput = host.querySelector('#kiko-sms-otp');
      assert.ok(phoneInput && otpInput);
      phoneInput.value = '13800138000';
      phoneInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      await tick();
      const sendBtn = [...host.querySelectorAll('button')].find(b => b.textContent.trim() === '发送验证码');
      assert.ok(sendBtn && !sendBtn.disabled);
      sendBtn.click();
      await tick();
      assert.ok(requests.some(r => r.url === '/api/v1/auth/sms-codes' && r.body?.phone === '13800138000'));
      assert.match(sendBtn.textContent, /s 后重发/);

      otpInput.value = '123456';
      otpInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      await tick();
      const form = host.querySelector('#kiko-sms-login-form');
      assert.ok(form);
      form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
      await tick();
      const sessionReq = requests.find(r => r.url === '/api/v1/auth/sms-sessions');
      assert.ok(sessionReq);
      assert.deepEqual(sessionReq.body, {
        phone: '13800138000',
        code: '123456',
        challenge_id: 'sms-ch-1',
        referral_code: 'ref-sms-1',
      });
      assert.equal(emitted.length, 1);
      assert.equal(emitted[0].entry, created ? 'registration' : undefined);
      assert.equal(emitted[0].session.user.phone, '+8613800138000');

      // Switching to email password login works cleanly.
      const switchPwd = [...host.querySelectorAll('button')].find(b => b.textContent.trim() === '使用邮箱密码登录');
      assert.ok(switchPwd);
      switchPwd.click();
      await tick();
      assert.ok(host.querySelector('#kiko-login-email'));
      assert.ok([...host.querySelectorAll('button')].some(b => b.textContent.trim() === '使用手机验证码登录'));
    } finally {
      app.unmount();
      host.remove();
      await tick();
    }
  }
});
