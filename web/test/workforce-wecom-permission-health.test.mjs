import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { Window } from 'happy-dom';
import { parse, compileScript } from '@vue/compiler-sfc';
import esbuild from 'esbuild';

const window = new Window();
globalThis.window=window;
for(const name of ['document','HTMLElement','Element','SVGElement','Node','Text','Comment','MutationObserver','ResizeObserver']){
 if(window[name])Object.defineProperty(globalThis,name,{configurable:true,value:window[name]});
}
const input="export {default as View} from './src/direction2/components/workforce/WorkforceWecomPermissionHealth.vue'; export {createApp,h,ref,nextTick} from 'vue';";
const built=await esbuild.build({stdin:{contents:input,resolveDir:process.cwd(),loader:'ts'},bundle:true,write:false,format:'esm',platform:'node',plugins:[{name:'view',setup(build){
 build.onResolve({filter:/^naive-ui$/},()=>({namespace:'fake',path:'naive'}));
 build.onLoad({filter:/^naive$/,namespace:'fake'},()=>({contents:"import {h} from 'vue'; const tag=(name)=>(_,{attrs,slots})=>h(name,attrs,slots.default()); export const NTag=tag('span'),NAlert=tag('div'),NButton=tag('button');",resolveDir:process.cwd()}));
 build.onResolve({filter:/api\/wecom-permission-health$/},()=>({namespace:'fake',path:'wecom'}));
 build.onLoad({filter:/wecom/,namespace:'fake'},()=>({contents:"export const wecomPermissionCapabilities=['groups','messages','contacts','documents','meetings','calendar','todos']; export const readWecomPermissionHealth=(...args)=>globalThis.wecomHealth(...args);"}));
 build.onLoad({filter:/\.vue$/},async({path})=>{const {descriptor}=parse(await fs.readFile(path,'utf8'));return {contents:compileScript(descriptor,{id:path,inlineTemplate:true}).content,loader:'ts'}});
}}]});
const {View,createApp,h,ref,nextTick}=await import(`data:text/javascript;base64,${Buffer.from(built.outputFiles[0].text).toString('base64')}`);
const flush=async()=>{await Promise.resolve();await nextTick();await nextTick();};
test('business permission expiration and recheck remain scoped to the binding',async()=>{
 const pending=[];globalThis.wecomHealth=(...args)=>new Promise((resolve,reject)=>pending.push({args,resolve,reject}));
 const scope=ref({workspace:'ws',employee:'emp',binding:'b',generation:1,revision:2,eligible:true});
 const host=document.createElement('div');document.body.append(host);
 const app=createApp({render:()=>h(View,scope.value)});app.mount(host);
 const result=(status,revision=2)=>({binding_id:'b',connection_generation:1,config_revision:revision,checking:false,results:{messages:{status,provider_error_code:status==='expired'?850003:undefined}}});
 const authLink=()=>host.querySelector('.wecom-health-authorization a');
 const assertAuthLink=()=>{
  const link=authLink();assert.ok(link);
  assert.equal(link.textContent,'前往企微授权');
  assert.equal(link.href,'https://work.weixin.qq.com/wework_admin/frame#/aiHelper/list?from=manage_tools&tab=manage');
  assert.equal(link.target,'_blank');assert.equal(link.rel,'noopener noreferrer');
 };
 try{
  await flush();assert.equal(pending.length,1);assert.equal(authLink(),null);pending[0].resolve(result('expired'));await flush();
  assert.match(host.textContent,/已过期，需重新授权/);
  assert.match(host.textContent,/部分权限需要重新授权/);assertAuthLink();
  host.querySelector('button').click();await flush();assert.equal(pending[1].args[3],true);
  scope.value={...scope.value,revision:3};await flush();assert.equal(pending[1].args[2].aborted,true);
  pending[1].resolve(result('expired'));await flush();assert.doesNotMatch(host.textContent,/部分权限需要重新授权/);assert.equal(authLink(),null);
  pending[2].resolve(result('unsupported',3));await flush();assert.match(host.textContent,/当前企业不支持/);assert.doesNotMatch(host.textContent,/部分权限需要重新授权/);assert.equal(authLink(),null);
  host.querySelector('button').click();await flush();pending[3].resolve(result('denied',3));await flush();assert.match(host.textContent,/未授权/);assertAuthLink();
  host.querySelector('button').click();await flush();pending[4].resolve(result('available',3));await flush();assert.match(host.textContent,/可用/);assert.doesNotMatch(host.textContent,/当前企业不支持/);assert.equal(authLink(),null);
  host.querySelector('button').click();await flush();pending[5].resolve(result('unavailable',3));await flush();assert.match(host.textContent,/检测失败/);assert.equal(authLink(),null);
 }finally{app.unmount();host.remove();delete globalThis.wecomHealth;}
});
