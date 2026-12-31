import {platformRequest,post} from './platform';
import type {SelectionRef} from './selectors';
export interface SharingSettings {mode:'public'|'custom'|'isolated';version:number}
export interface SharingDraft {name:string;mode:'directed'|'mutual';enabled:boolean;sources:SelectionRef[];targets:SelectionRef[]}
export interface SharingPolicy extends SharingDraft {id:string;workspace_id:string;agent_id:string;version:number;created_at:string;updated_at:string}
export interface SharingEdge {source:SelectionRef;target:SelectionRef;history_capability:string;unavailable_reason?:string}
const agentPath=(w:string,a:string)=>`/workspaces/${encodeURIComponent(w)}/agents/${encodeURIComponent(a)}`;
const path=(w:string,a:string)=>`${agentPath(w,a)}/sharing-policies`;
export const sharingPageSize = 20;
export const sharingApi={
 setMode:(w:string,a:string,settings:SharingSettings,signal:AbortSignal)=>platformRequest<SharingSettings>(`${agentPath(w,a)}/sharing-mode`,{method:'PUT',body:JSON.stringify(settings),signal}),
 list:(w:string,a:string,q:string,page:number,signal:AbortSignal)=>platformRequest<{items:SharingPolicy[];total:number;sharing:SharingSettings}>(`${path(w,a)}?${new URLSearchParams({q,page:String(page),page_size:String(sharingPageSize)})}`,{signal}),
 save:(w:string,a:string,draft:SharingDraft,id:string|undefined,version:number|undefined,signal:AbortSignal)=>platformRequest<SharingPolicy>(`${path(w,a)}${id?'/'+encodeURIComponent(id):''}`,{method:id?'PUT':'POST',body:JSON.stringify({...draft,...(id?{version}:{})}),signal}),
 remove:(w:string,a:string,id:string,version:number,signal:AbortSignal)=>platformRequest<void>(`${path(w,a)}/${encodeURIComponent(id)}?version=${version}`,{method:'DELETE',signal}),
 preview:(w:string,a:string,draft:SharingDraft,signal:AbortSignal)=>platformRequest<{edges:SharingEdge[]}>(`${path(w,a)}/preview`,{...post(draft),signal})
};
