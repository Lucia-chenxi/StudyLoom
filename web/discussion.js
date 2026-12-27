const feed=$('#feed'),question=$('#question'),submit=$('#send'),popover=$('#quote'),historyMenu=$('#conversations');
const libraries=new Map();
let pendingAsk=null,highlight=null;
const emptyChat=()=>({turns:[],draft:''});
function conversation(l=lesson){return l?.library?.sessions[l.library.active]}
function inView(session){return conversation()===session&&(mode==='chat'||mode==='both')}
function remember(lib){
 const raw=JSON.stringify({sessions:lib.sessions,active:lib.active});
 const payload={kind:'chat',id:lib.id,course:lib.courseID,text:raw};
 lib.writes=lib.writes.then(async()=>{
  if(raw===lib.disk)return;
  try{
   await sendNative('write',{...payload,previous:lib.disk});
   lib.disk=raw;
  }catch{if(lesson?.id===lib.id&&course?.id===lib.courseID)toast('本次对话未能存盘，请将需要的内容存入笔记。')}
 })
}
async function fetchLibrary(id,courseID){
 const raw=await sendNative('read',{id,kind:'chat'});
 const obj=raw?JSON.parse(raw):{sessions:[emptyChat()],active:0};
 for(const s of obj.sessions)for(const turn of s.turns){
  if(!turn.a&&!turn.error)turn.error='上次回答中断，问题已保留。'
 }
 const pending=stored('question-'+id,null);
 if(pending&&obj.sessions[pending.index])obj.sessions[pending.index].draft=pending.text;
 return {...obj,id,courseID,disk:raw,writes:Promise.resolve()}
}
async function showChat(){
 const l=lesson;
 if(!l||!canAsk())return;
 const chatKey=course.id+'/'+l.id;
 if(!l.library){
  feed.replaceChildren();question.value='';question.disabled=submit.disabled=true;
  if(!libraries.has(chatKey))libraries.set(chatKey,fetchLibrary(l.id,course.id));
  try{l.library=await libraries.get(chatKey)}
  catch{
   libraries.delete(chatKey);
   if(lesson===l){feed.textContent='未能打开本课对话。';feed.append(chatButton('重试','jump',showChat))}
   return
  }
 }
 if(lesson!==l)return;
 const s=conversation(l);
 question.disabled=false;question.value=s.draft||'';
 paintDiscussion()
}
function chatButton(text,name,fn){
 const b=document.createElement('button');b.type='button';
 if(name)b.innerHTML=svg(name);
 b.append(document.createTextNode(text));b.onclick=fn;
 return b
}
function block(parent,kind,text){
 const div=document.createElement('div');div.className=kind;div.textContent=text;parent.append(div);
 return div
}
function syncQuestion(){
 const session=conversation();
 const pending=pendingAsk&&pendingAsk.session===session;
 submit.innerHTML=svg(pending?'stop':'go');
 submit.title=pending?'停止回答':'发送问题（回车）';
 submit.setAttribute('aria-label',submit.title);
 submit.disabled=!session||(!pending&&!question.value.trim());
 question.style.height='auto';
 question.style.height=Math.min(82,question.scrollHeight)+'px'
}
function paintDiscussion(){
 const session=conversation();
 if(!session)return;
 hideQuote();feed.replaceChildren();
 if(!session.turns.length){
  const empty=block(feed,'empty','');
  empty.innerHTML=svg('codex')+'<strong>想问哪一段？</strong><p>写下你的问题，选中回答就能摘到笔记。</p><p>仅发送问题和最近 6 轮对话。<br>视频和笔记保留在本机。</p>'
 }
 for(const turn of session.turns){
  block(feed,'bubble',turn.q);
  const line=block(feed,'keyline','');line.innerHTML=svg('codex')+esc(turn.agent||agentName());
  const position=chatButton(clock(turn.time),'',()=>{seek(turn.time);toast('已定位到 '+clock(turn.time))});
  position.title='跳到提问时刻';line.append(position);
  if(turn.a){
   const response=block(feed,'answer',turn.a);response.dataset.when=turn.time;response.dataset.agent=turn.agent||agentName();
   const tools=block(feed,'toolbox','');
   tools.append(chatButton('复制','copy',async()=>{
    try{await sendNative('copy',{text:turn.a});toast('已复制')}catch{toast('请选择要复制的文字')}
   }),chatButton('存入笔记','note',()=>appendNote(turn.a,turn.time,turn.agent)));
  }else if(turn.error){
   block(feed,'problem',turn.error);
   block(feed,'toolbox','').append(chatButton('重试','jump',()=>ask(turn)))
  }else block(feed,'pending','正在回答')
 }
 syncQuestion();feed.scrollTop=feed.scrollHeight
}
async function ask(retry){
 const l=lesson,session=conversation();
 const q=retry?.q??question.value.trim();
 if(!l||!session||!q||!canAsk())return;
 if(pendingAsk){toast('第 '+pendingAsk.id+' 课正在回答，请稍候。');return}
 const context=session.turns.filter(t=>t.a&&t.connection===library.agent?.checked).slice(-6).map(t=>({q:t.q,a:t.a}));
 const turn=retry||{q,agent:agentName(),connection:library.agent?.checked,time:Math.floor(video.currentTime||0)};
 if(!retry){
  session.turns.push(turn);session.draft='';question.value='';put('question-'+l.id,null)
 }else{delete turn.error;turn.agent=agentName();turn.connection=library.agent?.checked}
 const key=l.id+'-'+Date.now();
 pendingAsk={id:l.number,key,session};
 remember(l.library);paintDiscussion();
 try{
  const reply=await sendNative('ask',{id:l.id,question:q,history:context,key});
  if(reply?.answer)turn.a=reply.answer;
  else turn.error=reply?.error||'回答中断，请重试。'
 }catch{turn.error='无法启动问答，问题已保留。'}
 finally{
  pendingAsk=null;remember(l.library);
  if(inView(session))paintDiscussion();
  else if(lesson&&turn.a)toast('第 '+l.number+' 课的回答已收到');
  if(conversation())syncQuestion();
  if(turn.error&&turn.error!=='已停止回答。'&&!restricted){
   try{
    const current=await api('index');
    if(!current.agent?.chat){
     library=current;updateAppbar();toast('问答暂不可用，问题已保留。请回到课程清单重新连接。')
    }
   }catch{}
  }
 }
}
question.oninput=()=>{
 const s=conversation();
 if(!s)return;
 s.draft=question.value;put('question-'+lesson.id,JSON.stringify({index:lesson.library.active,text:s.draft}));
 syncQuestion()
};
question.onkeydown=e=>{
 if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing&&e.keyCode!==229){e.preventDefault();ask()}
};
submit.onclick=()=>{
 if(pendingAsk&&pendingAsk.session===conversation())sendNative('cancel',{key:pendingAsk.key});
 else ask()
};
function switchChat(index){
 const lib=lesson.library;
 if(!lib)return;
 lib.active=index;remember(lib);historyMenu.hidden=true;
 question.value=conversation().draft||'';paintDiscussion();question.focus()
}
$('#newChat').onclick=()=>{
 const lib=lesson?.library;
 if(!lib)return;
 if(!conversation().turns.length&&!conversation().draft){question.focus();return}
 const emptyIndex=lib.sessions.findIndex(s=>!s.turns.length&&!s.draft);
 if(emptyIndex>=0)switchChat(emptyIndex);else switchChat(lib.sessions.push(emptyChat())-1)
};
$('#past').onclick=()=>{
 if(!historyMenu.hidden){historyMenu.hidden=true;return}
 const lib=lesson?.library;
 if(!lib)return;
 historyMenu.replaceChildren();
 for(let i=lib.sessions.length-1;i>=0;i--){
  const item=chatButton(lib.sessions[i].turns[0]?.q||lib.sessions[i].draft||'新对话','',()=>switchChat(i));
  if(i===lib.active)item.className='selected';
  historyMenu.append(item)
 }
 historyMenu.hidden=false
};
document.addEventListener('pointerdown',e=>{
 if(!e.target.closest('#conversations,#past'))historyMenu.hidden=true
});
function hideQuote(){popover.hidden=true;highlight=null}
function locateQuote(){
 const s=window.getSelection();
 if(!lesson||!s?.rangeCount||s.isCollapsed||!s.toString().trim())return hideQuote();
 const range=s.getRangeAt(0),container=range.commonAncestorContainer;
 const a=(container.nodeType===1?container:container.parentElement)?.closest('.answer');
 if(!a||!feed.contains(a))return hideQuote();
 const rect=feed.getBoundingClientRect();
 const first=Array.from(range.getClientRects()).find(r=>r.bottom>rect.top&&r.top<rect.bottom&&r.width>1);
 if(!first)return hideQuote();
 highlight={text:s.toString().trim(),time:Number(a.dataset.when),agent:a.dataset.agent,lesson};
 popover.hidden=false;
 const below=first.top<popover.offsetHeight+12;
 popover.classList.toggle('below',below);
 popover.style.top=(below?first.bottom+8:first.top-popover.offsetHeight-9)+'px';
 popover.style.left=clamp(first.left+(first.width-popover.offsetWidth)/2,8,innerWidth-popover.offsetWidth-8)+'px'
}
document.addEventListener('selectionchange',locateQuote);
feed.addEventListener('scroll',locateQuote);
popover.onmousedown=e=>e.preventDefault();
popover.onclick=()=>{
 const value=highlight;
 if(!value||value.lesson!==lesson)return;
 hideQuote();window.getSelection().removeAllRanges();appendNote(value.text,value.time,value.agent)
};
async function appendNote(text,time,agent){
 const l=lesson;
 if(!l||!text.trim())return;
 if(l.busy||editor.readOnly){toast('笔记暂不可用，请稍后再试。');return}
 const prior=editor.value;
 const tag=clock(time)+' · 来自 '+(agent||agentName());
 const fragment=(prior.trim()?'\n\n':'')+tag+'\n'+text;
 editor.value=prior+fragment;
 draft(l);
 editor.scrollTop=editor.scrollHeight;
 if(await saveNote()){
  if(lesson===l){
   const message='已存入第 '+l.number+' 课笔记';
   if(mode==='chat')toast(message,'查看',()=>{setMode('both');editor.scrollTop=editor.scrollHeight});
   else toast(message)
  }
 }else if(lesson===l){
  if(mode==='chat')setMode('both');
  toast('已加入草稿，请核对后保存。')
 }
}
