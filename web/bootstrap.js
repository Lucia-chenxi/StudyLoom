const $=selector=>document.querySelector(selector),all=selector=>[...document.querySelectorAll(selector)];
const svg=name=>'<svg class="i '+name+'" aria-hidden="true"><use href="#i-'+name+'"/></svg>';
$('#symbols').innerHTML=Object.entries(iconMap).map(([name,shape])=>'<symbol id="i-'+name+'" viewBox="0 0 24 24">'+shape+'</symbol>').join('');
const esc=x=>String(x??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const two=n=>String(n).padStart(2,'0');
const clamp=(x,low,high)=>Math.max(low,Math.min(x,high));
const clock=v=>two(Math.floor(Math.max(0,v||0)/60))+':'+two(Math.floor(Math.max(0,v||0)%60));
const durationText=m=>m<60?m+' 分钟':Math.floor(m/60)+' 小时'+(m%60?' '+m%60+' 分':'');
const sizeText=n=>n>1073741824?(n/1073741824).toFixed(1)+' GB':n>1048576?(n/1048576).toFixed(1)+' MB':Math.ceil(n/1024)+' KB';
const wait=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const scene=$('#sceneSource').content.querySelector('img').src;
const portable=Boolean(boot.portable), paired=Boolean(boot.mobile);
const bridge=window.webkit?.messageHandlers?.loom;
const restricted=portable||paired;
const narrow=matchMedia('(max-width: 799px)');
const touchPhone=/Android|iPhone|iPod|iPad|Mobile/i.test(navigator.userAgent)||(navigator.platform==='MacIntel'&&navigator.maxTouchPoints>1);
const canAsk=()=>!restricted&&!touchPhone&&!narrow.matches&&Boolean(library.agent?.chat);
const agentName=()=>library.agent?.name||'Agent';
const studio=$('#studio'), video=$('video'), editor=$('#editor'), save=$('#save'), msg=$('#message'), statusText=$('#status');
let library={},course=null,states={},rows=[],topics=[],nav=[],plan=[],progress=[],lesson=null,rate=1.5,toastTimer;
const local=k=>{try{return localStorage.getItem(k)}catch{return null}};
const localPut=(k,v)=>{try{if(v===null)localStorage.removeItem(k);else localStorage.setItem(k,v);return true}catch{return false}};
function toast(text,action,fn){
 const t=$('#toast');clearTimeout(toastTimer);t.textContent=text;t.hidden=false;
 if(action){const b=document.createElement('button');b.textContent=action;b.onclick=()=>{t.hidden=true;fn()};t.append(b)}
 toastTimer=setTimeout(()=>{t.hidden=true},3800)
}
async function api(op,body={},options={}){
 const result=await fetch('/api/'+op,{method:'POST',headers:{'Content-Type':'application/json','X-StudyLoom':'1'},body:JSON.stringify(body),...options});
 const data=await result.json().catch(()=>null);
 if(!result.ok){const error=new Error(data?.error||'连接中断，请重新打开学习工坊。');error.status=result.status;throw error}
 return data
}
const get=k=>states[k]??null;
const stored=(key,fallback)=>{try{return JSON.parse(get(key))??fallback}catch{return fallback}};
const statePrefix=id=>'studyloom.'+id+'.';
let waiting=new Map(),writeTimer,sequence=Promise.resolve(),retrying=false;
function put(key,value){
 if(!course)return false;
 if(value===null)delete states[key];else states[key]=value;
 const ok=localPut(statePrefix(course.id)+key,value);
 if(portable)return ok;
 const id=course.id;
 if(!waiting.has(id))waiting.set(id,new Map());
 waiting.get(id).set(key,value);
 clearTimeout(writeTimer);
 if(key.startsWith('progress-')||key==='last')flush();else writeTimer=setTimeout(()=>flush(),175);
 return ok
}
function flush(exiting=false){
 clearTimeout(writeTimer);
 const pending=waiting;waiting=new Map();
 for(const [id,entries] of pending){
  const changes=[...entries].map(([key,value])=>({key,value}));
  const write=async()=>{
   try{
    await api('state',{id,changes},{keepalive:JSON.stringify(changes).length<14000});
    retrying=false
   }catch{
    if(!retrying)toast('连接中断，进度已暂存在本设备。重新连接后会再试。');
    retrying=true;
    if(course?.id===id){
     if(!waiting.has(id))waiting.set(id,new Map());
     for(const [k,v] of entries)if((get(k)??null)===v&&!waiting.get(id).has(k))waiting.get(id).set(k,v);
     if(!exiting){clearTimeout(writeTimer);writeTimer=setTimeout(()=>flush(),3500)}
    }
   }
  };
  if(exiting)write();else sequence=sequence.then(write)
 }
 return sequence
}
function portableState(id){
 const out={};
 try{for(let i=0;i<localStorage.length;i++){
  const key=localStorage.key(i);if(key.startsWith(statePrefix(id)))out[key.slice(statePrefix(id).length)]=local(key)
 }}catch{}
 return out
}
function exportText(text,name){
 const data=new Blob([text],{type:'text/markdown;charset=utf-8'});
 const url=URL.createObjectURL(data);download(url,name);setTimeout(()=>URL.revokeObjectURL(url),5000)
}
function download(url,name){
 if(bridge&&!portable){
  bridge.postMessage({op:'download',path:url,name}).then(ok=>{if(ok)toast('已保存到本机')}).catch(()=>toast('下载失败，请检查空间后重试。'));
  return
 }
 const a=document.createElement('a');a.href=url;a.download=name;document.body.append(a);a.click();a.remove()
}
let activeQuery=null;
async function sendNative(op,args={}){
 if(op==='fullscreen'){
  try{
   if(bridge)return await bridge.postMessage({op,...args});
   if(args.value&&!document.fullscreenElement){
    if(studio.requestFullscreen)await studio.requestFullscreen();
    else if(video.webkitEnterFullscreen)video.webkitEnterFullscreen()
   }else if(!args.value&&document.fullscreenElement)await document.exitFullscreen()
  }catch{}
  return
 }
 if(op==='copy'){
  if(bridge)return bridge.postMessage({op,text:args.text});
  return navigator.clipboard.writeText(args.text)
 }
 if(op==='ask'){
  if(!canAsk())throw Error('尚未连接');
  const abort=new AbortController();activeQuery={key:args.key,abort};
  try{
   const answer=await api('ask',{question:args.question,history:args.history},{signal:abort.signal});
   return {answer}
  }catch(e){
   if(e.name==='AbortError')return {error:'已停止回答。'};
   return {error:e.message||'连接失败，请重试。'}
  }finally{activeQuery=null}
 }
 if(op==='cancel'){if(activeQuery?.key===args.key)activeQuery.abort.abort();return true}
 if(op==='openNotes'){
  if(!restricted)return api('folder',{id:course.id});
  return showNotebook()
 }
 if(op==='read'||op==='write'){
  const id=args.course||course.id;
  if(portable){
   const key=statePrefix(id)+'saved-'+args.id;
   const previous=local(key);
   if(op==='read')return previous;
   if(previous!==args.previous||!localPut(key,args.text))throw Error('保存失败');
   return true
  }
  return api(op,{id,note:{lesson:args.id,kind:args.kind||'note',text:args.text,previous:args.previous}})
 }
}
function returnFromFull(){if(lesson&&mode==='video')setMode(priorMode,false)}
document.addEventListener('fullscreenchange',()=>{if(!document.fullscreenElement)returnFromFull()});
video.addEventListener('webkitendfullscreen',returnFromFull);
const themes={pink:'浅粉色',blue:'克莱因蓝与亮黄',red:'安可拉红',mono:'黑白极简'};
function setTheme(theme,saveTheme=false){
 if(!Object.hasOwn(themes,theme))theme='pink';
 document.documentElement.dataset.theme=theme;
 all('[data-swatch]').forEach(b=>b.setAttribute('aria-pressed',b.dataset.swatch===theme));
 if(saveTheme){
  localPut('studyloom-theme',theme);
  if(!restricted){library.theme=theme;api('theme',{theme}).catch(()=>toast('配色仅在本设备保留。'))}
 }
}
for(const palette of all('.palette')){
 palette.innerHTML=Object.entries(themes).map(([name,title])=>'<button data-swatch="'+name+'" aria-label="'+title+'" title="'+title+'"><i></i></button>').join('');
 palette.onclick=e=>{const node=e.target.closest('[data-swatch]');if(node)setTheme(node.dataset.swatch,true)}
}
setTheme(local('studyloom-theme')||boot.theme||'pink');
const sheet=$('#sheet'),content=$('#sheetBody'),actions=$('#sheetActions');
let closeHandler=null;
function inform(message=''){
 const el=$('#sheetMessage');el.hidden=!message;el.textContent=message
}
function show(title,html,kind=''){
 $('#sheetTitle').textContent=title;sheet.className=kind;
 content.innerHTML=html;actions.replaceChildren();inform();closeHandler=null;
 if(!sheet.open)sheet.showModal();content.scrollTop=0
}
function closeSheet(){
 if(!sheet.open)return;
 if(closeHandler&&closeHandler()===false)return;
 closeHandler=null;sheet.close()
}
sheet.oncancel=e=>{e.preventDefault();closeSheet()};
$('#sheetClose').onclick=closeSheet;
function action(text,fn,primary=false,id=''){
 const btn=document.createElement('button');btn.textContent=text;
 btn.className=primary?'primary':'secondary';if(id)btn.id=id;
 btn.onclick=async()=>{btn.disabled=true;try{await fn()}catch(e){inform(e.message)}finally{btn.disabled=false}};
 actions.append(btn);return btn
}
function setAvailability(){
 document.body.classList.toggle('no-agent',!canAsk());
 document.body.classList.toggle('managed',!restricted&&!touchPhone);
 document.body.classList.toggle('reader',restricted);
 all('.agentLabel').forEach(el=>el.textContent=agentName());
 $('[data-mode=chat]').title='只显示 '+agentName();
 $('#question').placeholder='向 '+agentName()+' 提问…';
 $('#question').ariaLabel=$('#question').placeholder;
 if(lesson&&!canAsk()&&mode!=='video')setMode('notes',false);
}
narrow.addEventListener('change',()=>{setAvailability();if(lesson&&canAsk()&&mode!=='video')setMode(get('layout')||'both',false)});

