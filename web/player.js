function notice(text='',action,fn){
 msg.textContent=text;msg.hidden=!text;
 if(action){
  const b=document.createElement('button');b.textContent=action;b.onclick=fn;msg.append(b)
 }
}
function draftKey(l){return 'draft-'+l.id}
function draft(l){
 const key=draftKey(l),value=editor.value;
 const dirty=value!==(l.previous??'');
 const ok=put(key,dirty?JSON.stringify({value,base:l.previous}):null);
 statusText.textContent=dirty?(ok?'草稿已保留':'尚未保存'):l.previous!==null?'已保存':'';
 save.disabled=l.busy||editor.readOnly||!value.trim();
 l.blockExit=dirty&&!ok;
}
function conflict(l,disk){
 notice('本地笔记有更新，草稿已保留。','合并查看',()=>{
  l.previous=disk;
  editor.value=[disk,editor.value].filter(Boolean).join('\n\n');
  draft(l);notice('请核对合并内容，再保存。')
 })
}
async function loadNote(l){
 editor.value='';editor.readOnly=true;save.disabled=true;statusText.textContent='';notice();
 const pending=stored(draftKey(l),null);
 try{
  const disk=await sendNative('read',{id:l.id});
  if(lesson!==l)return;
  l.previous=pending?pending.base:disk;
  editor.value=pending?pending.value:(disk??'');editor.readOnly=false;
  if(pending&&disk!==l.previous){
   if(disk===editor.value)l.previous=disk;else conflict(l,disk)
  }
  draft(l)
 }catch{
  if(lesson!==l)return;
  editor.value=pending?.value??'';
  notice('未能读取笔记，请检查文件夹。','重试',()=>loadNote(l))
 }
}
editor.oninput=()=>{if(lesson)draft(lesson)};
async function saveNote(){
 const l=lesson;
 if(!l||save.disabled)return false;
 const text=editor.value;
 l.busy=true;save.disabled=true;statusText.textContent='保存中…';notice();
 try{
  await sendNative('write',{id:l.id,text,previous:l.previous});
  l.previous=text;
  if(lesson===l){draft(l);await flush();if(portable)statusText.textContent='已存到本浏览器'}
  return true
 }catch{
  if(lesson!==l)return false;
  statusText.textContent='未保存';
  let disk=l.previous;
  try{disk=await sendNative('read',{id:l.id})}catch{}
  if(disk!==l.previous)conflict(l,disk);
  else notice('保存失败，草稿已保留，请检查本地文件夹。');
  return false
 }finally{
  l.busy=false;
  if(lesson===l)save.disabled=!editor.value.trim()||editor.readOnly
 }
}
save.onclick=saveNote;
for(const b of all('.openNotes'))b.onclick=()=>sendNative('openNotes').catch(e=>toast(e.message));
function canLeave(){
 if(lesson?.busy)return false;
 if(lesson?.blockExit){notice('本机草稿空间不足，请先保存笔记。');return false}
 return true
}

const modeButtons=all('[data-mode]');
let mode=get('layout')||'both', priorMode='both',idleTimer;
if(!['both','chat','notes'].includes(mode))mode='both';
function wake(){
 studio.classList.remove('quiet');clearTimeout(idleTimer);
 if(mode==='video'&&!video.paused)idleTimer=setTimeout(()=>{
  if(mode==='video'&&!video.paused&&!$('.tools:hover')&&!$('.topbar:hover'))studio.classList.add('quiet')
 },2400)
}
function sizeLimits(horizontal){
 const r=(horizontal?$('.workspace'):$('.side')).getBoundingClientRect();
 if(horizontal)return [Math.max(44,42000/r.width),Math.min(83,100-34400/r.width)];
 return [Math.max(22,21800/r.height),Math.min(78,100-19000/r.height)]
}
function reportSizes(){
 if(studio.hidden||mode==='video'||narrow.matches)return;
 for(const [selector,measured,name] of [['#split','.cinema','width'],['#divider','.chat','height']]){
  if(name==='height'&&mode!=='both')continue;
  const split=$(selector);
  const [lo,hi]=sizeLimits(name==='width');
  split.setAttribute('aria-valuemin',Math.round(lo));
  split.setAttribute('aria-valuemax',Math.round(hi));
  split.setAttribute('aria-valuenow',Math.round(100*$(measured).getBoundingClientRect()[name]/split.parentElement.getBoundingClientRect()[name]));
 }
}
function geometry(){
 const width=clamp(Number(get('width-'+mode))||(mode==='notes'?70:67),44,83);
 const height=clamp(Number(get('divider'))||56,22,78);
 studio.style.setProperty('--video',width+'%');
 studio.style.setProperty('--chat',height+'%');
 reportSizes()
}
function setMode(next,system=true){
 if(next!=='video'&&(!canAsk()||!['chat','both','notes'].includes(next)))next='notes';
 if(next==='video'&&mode!=='video')priorMode=mode;
 if(system&&(mode==='video')!==(next==='video'))sendNative('fullscreen',{value:next==='video'});
 mode=next;studio.dataset.mode=mode;
 if(mode!=='video'&&canAsk())put('layout',mode);
 modeButtons.forEach(b=>b.setAttribute('aria-pressed',b.dataset.mode===mode));
 $('#full').innerHTML=svg(mode==='video'?'restore':'full');
 geometry();wake();hideQuote();$('#conversations').hidden=true;
 if(mode==='both'||mode==='chat')showChat();
}
modeButtons.forEach(b=>b.onclick=()=>setMode(b.dataset.mode));
addEventListener('course-exit-fullscreen',()=>{
 if(mode==='video')setMode(priorMode,false)
});
function resizeBar(node,horizontal){
 const element=horizontal?$('.workspace'):$('.side');
 const key=()=>horizontal?'width-'+mode:'divider';
 function adjust(value){
  const ratio=clamp(value,...sizeLimits(horizontal));
  put(key(),String(ratio));geometry()
 }
 node.onpointerdown=e=>{
  if(e.button!==0)return;
  e.preventDefault();node.setPointerCapture(e.pointerId);studio.classList.add(horizontal?'dragX':'dragY');
  hideQuote()
 };
 node.onpointermove=e=>{
  if(!node.hasPointerCapture(e.pointerId))return;
  const rect=element.getBoundingClientRect();
  adjust(horizontal?100*(e.clientX-rect.left)/rect.width:100*(e.clientY-rect.top)/rect.height)
 };
 node.onlostpointercapture=()=>studio.classList.remove('dragX','dragY');
 node.ondblclick=()=>{put(key(),null);geometry()};
 node.onkeydown=e=>{
  const delta=horizontal?{ArrowLeft:-2,ArrowRight:2}:{ArrowUp:-2,ArrowDown:2};
  if(delta[e.key]){e.preventDefault();adjust(Number(node.getAttribute('aria-valuenow'))+delta[e.key])}
 }
}
resizeBar($('#split'),true);resizeBar($('#divider'),false);
studio.onmousemove=wake;
function collapseQueue(on){
 studio.classList.toggle('collapsed',on);$('#queueToggle').setAttribute('aria-expanded',!on);
 put('queue',on?'hidden':'open');
 if(!on)revealRow()
}
$('#queueToggle').onclick=()=>collapseQueue(!studio.classList.contains('collapsed'));
function revealRow(){
 requestAnimationFrame(()=>{
  const node=$('#queue .active'),queue=$('#queue');
  if(!node||!queue.clientHeight)return;
  const y=node.getBoundingClientRect().top-queue.getBoundingClientRect().top;
  if(y<0||y+node.offsetHeight>queue.clientHeight)queue.scrollTop+=y
 })
}
function queueRows(){
 const topic=lesson.row.closest('section');
 $('#topicId').textContent='专题 '+topic.dataset.topic;
 $('#topic').textContent=topic.querySelector('h2').textContent.replace('｜',' · ');
 $('#queueRate').textContent=rate+'× 用时';
 const queue=$('#queue');queue.replaceChildren();
 for(const r of topic.querySelectorAll('article')){
  const i=Number(r.dataset.lesson)-1,b=document.createElement('button');
  b.className='queued'+(r===lesson.row?' active':'');b.innerHTML='<span class="index"></span><span class="label"></span><span class="spacer"></span><time></time><span class="state"></span>';
  b.querySelector('.index').textContent=r.dataset.lesson;
  b.querySelector('.label').textContent=r.querySelector('.label').textContent;
  b.title=b.querySelector('.label').textContent;
  b.querySelector('time').textContent=clock(Math.round(Number(r.dataset.duration)/rate));
  b.onclick=()=>{if(i!==lesson.i)openLesson(i)};
  paintRow(b,i);queue.append(b)
 }
 revealRow()
}

// WebKit can leave the composited video blank after a seek while paused.
const still=$('#still');
let previewRequest=0,previewTimer;
function clearStill(){
 previewRequest++;clearTimeout(previewTimer);
 still.hidden=true;still.removeAttribute('src')
}
function pausedPreview(){
 if(!bridge||!lesson||!video.paused||video.ended||video.seeking)return;
 const ticket=++previewRequest,l=lesson,time=video.currentTime;
 clearTimeout(previewTimer);
 previewTimer=setTimeout(async()=>{
  try{
   const image=await bridge.postMessage({op:'preview',id:course.id,file:course.lessons[l.i].file,time});
   if(image&&ticket===previewRequest&&l===lesson&&video.paused&&!video.ended){
    still.src=image;still.hidden=false
   }
  }catch{}
 },90)
}
video.onseeking=clearStill;
video.onseeked=()=>{pausedPreview();record(true)};
video.onplay=clearStill;
const timeline=$('#timeline'),playButton=$('#play');
function mediaMatches(l){return !!l&&video.currentSrc===l.url&&Number.isFinite(video.duration)&&video.duration>0}
function updateBar(){
 const d=video.duration,t=video.currentTime;
 if(!Number.isFinite(d))return;
 timeline.max=d;timeline.value=t;timeline.style.setProperty('--value',100*t/d+'%');
 $('#elapsed').textContent=clock(t);$('#total').textContent=clock(Math.round(d));
 timeline.setAttribute('aria-valuetext',clock(t)+' / '+clock(Math.round(d)))
}
function record(force=false){
 const l=lesson;
 if(!mediaMatches(l)||l.done||!l.started||l.loading)return;
 if(!force&&performance.now()-l.recorded<1750)return;
 l.recorded=performance.now();
 const p=progress[l.i],ranges=l.carried.slice(),played=video.played;
 for(let i=0;i<played.length;i++)ranges.push([played.start(i),played.end(i)]);
 p.ranges=union(ranges);
 if(!video.seeking)p.position=video.currentTime;
 const live=$('#queue .active .state');
 if(live&&live.textContent==='未学'&&p.ranges.length)live.textContent='学习中';
 if(!put(progressKey(l.row),JSON.stringify(p))&&!l.warned){l.warned=true;toast('进度存储空间不足，请先保存笔记。')}
}
function round(){
 const p=progress[lesson.i];
 $('#round').innerHTML=lesson.done?svg('check')+'已学 '+p.passes+' 遍':svg('jump')+(p.passes?'正在看第 '+(p.passes+1)+' 遍':'第 1 遍');
 $('.mobilepass').textContent=lesson.done?'已学 '+p.passes+' 遍':'第 '+(p.passes+1)+' 遍';
 $('#round').title='播至结尾并累计看过本遍至少 95% 后自动记为学完。'
}
function finish(){
 const l=lesson;
 if(!mediaMatches(l)||l.done||!l.started||!video.ended)return;
 record(true);
 const p=progress[l.i];
 if(coverage(p)>=.95*video.duration){
  l.done=true;
  p.passes+=1;p.position=0;p.ranges=[];
  put(progressKey(l.row),JSON.stringify(p));
  toast('第 '+l.number+' 课已学完 '+p.passes+' 遍')
 }else{
  p.position=firstMissing(p);
  put(progressKey(l.row),JSON.stringify(p));
  toast('还有片段未看完，点播放可从缺口续看。')
 }
 round();paintRow(l.row,l.i);queueRows();refresh();wake()
}
function resetMedia(start,autoplay){
 const l=lesson;
 clearStill();
 l.carried=progress[l.i].ranges.slice();l.started=false;l.done=false;l.loading=true;l.recorded=-Infinity;
 $('.err').hidden=true;
 timeline.value=0;timeline.style.setProperty('--value','0%');
 $('#elapsed').textContent=clock(start);$('#total').textContent=clock(Math.round(+l.row.dataset.duration));
 video.src=l.url;
 video.defaultPlaybackRate=rate;video.playbackRate=rate;
 video.onloadedmetadata=()=>{
  if(!mediaMatches(l)||l!==lesson)return;
  l.loading=false;
  studio.style.setProperty('--ratio',String(video.videoWidth/video.videoHeight||16/9));
  if(start>0&&start<video.duration-.1)video.currentTime=start;
  video.playbackRate=rate;updateBar()
 };
 round();playIcon(false);
 if(autoplay)playMedia()
}
function playMedia(){
 const l=lesson;
 video.play().catch(e=>{
  if(l===lesson&&e.name!=='AbortError'&&!video.error)toast('点播放继续学习')
 })
}
function seek(t){
 if(!lesson||!Number.isFinite(video.duration))return;
 if(lesson.until&&t>=lesson.until)lesson.until=null;
 const time=clamp(t,0,video.duration);
 if(lesson.done){resetMedia(time,false);return}
 video.currentTime=time;updateBar()
}
function togglePlay(){
 if(!lesson)return;
 if(lesson.done){resetMedia(0,true);return}
 if(video.ended){video.currentTime=progress[lesson.i].position;playMedia();return}
 if(video.paused)playMedia();else video.pause()
}
function playIcon(playing){
 playButton.innerHTML=svg(playing?'pause':'play');
 playButton.setAttribute('aria-label',playing?'暂停':'播放')
}
video.ontimeupdate=()=>{
 if(!lesson)return;updateBar();record();
 if(lesson.until&&lesson.until<video.duration-.5&&video.currentTime>=lesson.until&&!video.paused){
  lesson.until=null;video.pause();record(true);toast('今天的片段已看完。点播放可继续。')
 }
};
video.onplaying=()=>{if(lesson){
 lesson.started=true;playIcon(true);wake();
 const state=$('#queue .active .state');
 if(state&&state.textContent==='未学')state.textContent='学习中'
}};
video.onpause=()=>{if(video.paused){playIcon(false);record(true);wake();pausedPreview()}};
video.onended=finish;
video.onerror=()=>{if(lesson&&video.error){$('.err').hidden=false;$('.err div').textContent=lesson.row.querySelector('.file').textContent}};
$('#retryVideo').onclick=()=>resetMedia(progress[lesson.i].position,true);
timeline.oninput=()=>seek(+timeline.value);
timeline.onmousemove=e=>{
 const rect=timeline.getBoundingClientRect(),pos=clamp(e.clientX-rect.left,0,rect.width);
 const preview=$('#preview');preview.textContent=clock(pos/rect.width*Number(timeline.max));
 preview.style.left=clamp(pos,32,rect.width-32)+'px';preview.hidden=false
};
timeline.onmouseleave=()=>{$('#preview').hidden=true};
$('#speeds').onchange=e=>{rate=Number(e.target.value);video.defaultPlaybackRate=rate;video.playbackRate=rate;if(lesson)queueRows()};
function volume(){
 const n=video.muted?0:video.volume;
 $('#mute').innerHTML=svg(n>0?'vol':'mute');
 $('#volume').value=n;$('#volume').style.setProperty('--value',n*100+'%')
}
$('#mute').onclick=()=>{if(video.volume===0)video.volume=.6;video.muted=!video.muted;volume()};
$('#volume').oninput=e=>{video.volume=Number(e.target.value);video.muted=video.volume===0;volume()};
video.onvolumechange=volume;
playButton.onclick=togglePlay;video.onclick=togglePlay;
$('#full').onclick=()=>setMode(mode==='video'?priorMode:'video');

function leave(){
 if(!lesson)return;
 record(true);video.pause();paintRow(lesson.row,lesson.i);
 clearTimeout(toastTimer);$('#toast').hidden=true;hideQuote();
 lesson=null;clearStill();video.onloadedmetadata=null;video.removeAttribute('src');video.load();
 refresh()
}
function openLesson(i,at=null,until=null){
 if(!lesson){mode=canAsk()?(get('layout')||'both'):'notes';priorMode=mode}
 if(!rows[i]||!canLeave())return;
 leave();
 const row=rows[i],id=row.dataset.sid,number=row.dataset.lesson,p=progress[i];
 const l=lesson={id,number,i,row,until,url:row.querySelector('a').href,previous:null,busy:false};
 $('#shell').inert=true;document.body.style.overflow='hidden';studio.hidden=false;
 $('#lessonNo').textContent='第 '+number+' 课';$('#lessonName').textContent=row.querySelector('.label').textContent;
 $('#lessonName').title=$('#lessonName').textContent;$('#num').textContent='第 '+number+' 课';
 $('#prev').disabled=i===0;$('#next').disabled=i===rows.length-1;
 $('#phonePrev').disabled=i===0;$('#phoneNext').disabled=i===rows.length-1;
 put('last',id);loadNote(l);setMode(mode,false);queueRows();collapseQueue(get('queue')==='hidden');
 resetMedia(at??p.position,true);studio.focus({preventScroll:true})
}
function closeLesson(){
 if(!lesson||!canLeave())return;
 const row=lesson.row;
 if(mode==='video')setMode(priorMode);
 leave();studio.hidden=true;$('#shell').inert=false;document.body.style.overflow='';
 row.querySelector('a').focus({preventScroll:true});
 if(row.getBoundingClientRect().top<72||row.getBoundingClientRect().bottom>innerHeight)row.scrollIntoView({block:'center'})
}
$('#back').onclick=closeLesson;
$('#prev').onclick=()=>openLesson(lesson.i-1);
$('#next').onclick=()=>openLesson(lesson.i+1);
addEventListener('pagehide',()=>{record(true);flush(true)});
document.addEventListener('visibilitychange',()=>{if(document.hidden){record(true);flush(true)}});
$('#phonePrev').onclick=()=>$('#prev').click();
$('#phoneNext').onclick=()=>$('#next').click();
$('#phoneBack').onclick=closeLesson;
function onViewport(){
 const vp=window.visualViewport;
 studio.classList.toggle('typing',!!vp&&narrow.matches&&vp.height<innerHeight*.8);
 if(!vp||!narrow.matches){studio.style.removeProperty('--vph');studio.style.removeProperty('--vpt');return}
 studio.style.setProperty('--vph',vp.height+'px');
 studio.style.setProperty('--vpt',vp.offsetTop+'px')
}
window.visualViewport?.addEventListener('resize',onViewport);window.visualViewport?.addEventListener('scroll',onViewport);onViewport();

addEventListener('resize',()=>{hideQuote();reportSizes();revealRow()});
document.addEventListener('keydown',e=>{
 if(!lesson||e.isComposing||sheet.open)return;
 if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='s'){e.preventDefault();save.click();return}
 if(e.key==='Escape'){
  e.preventDefault();
  if(!$('#quote').hidden){hideQuote();return}
  if(!$('#conversations').hidden){$('#conversations').hidden=true;return}
  if(mode==='video')setMode(priorMode);else closeLesson();
  return
 }
 if(e.target.matches('input,textarea,select,[role=separator]')||e.metaKey||e.ctrlKey||e.altKey)return;
 if(e.code==='Space'&&!e.target.matches('button')){e.preventDefault();togglePlay()}
 if(e.key==='ArrowRight'||e.key==='ArrowLeft'){e.preventDefault();seek(video.currentTime+(e.key==='ArrowRight'?5:-5))}
 if(e.key.toLowerCase()==='f')$('#full').click()
});
