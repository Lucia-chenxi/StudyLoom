const progressKey=r=>'progress-'+r.dataset.sid;
function union(ranges){
 const result=[];
 for(const pair of ranges.sort((a,b)=>a[0]-b[0])){
  const [a,b]=pair,end=result[result.length-1];
  if(end&&a<=end[1]+.1)end[1]=Math.max(b,end[1]);
  else if(b>a)result.push([a,b])
 }
 return result
}
const coverage=p=>p.ranges.reduce((n,[a,b])=>n+b-a,0);
function firstMissing(p){let t=0;for(const [a,b] of p.ranges){if(a>t+.4)break;t=b}return t}
function paintRow(r,i){
 const p=progress[i],tag=r.querySelector('.state');
 r.classList.toggle('done',p.passes>0);
 tag.innerHTML=p.passes?svg('check')+'已学 '+Number(p.passes)+' 遍':coverage(p)>0?'学习中':'未学';
 tag.title='累计看过本遍至少 95% 并播至结尾自动计次。'+(p.position?'上次播放到 '+clock(p.position):'')
}
function partDone(part){
 const p=progress[course.lessons.findIndex(l=>l.id===part.id)];
 if(p.passes)return true;
 const len=part.to-part.from;
 if(!part.from&&part.to===course.lessons.find(l=>l.id===part.id).duration)return false;
 return p.ranges.reduce((n,[a,b])=>n+Math.max(0,Math.min(b,part.to)-Math.max(a,part.from)),0)>=len*.95
}
function refresh(){
 if(!course)return;
 const done=progress.filter(p=>p.passes).length;
 $('#count').textContent='已学 '+done+' / '+rows.length;
 $('#catalog .track span').style.width=100*done/rows.length+'%';
 $('#resume span').textContent=done===rows.length?'回顾课程':(!done&&!progress.some(p=>coverage(p)>0))?'开始学习':'继续学习';
 topics.forEach((d,i)=>nav[i].classList.toggle('done',!d.querySelector('article:not(.done)')));
 let current;
 for(const [i,day] of plan.entries()){
  const finished=course.schedule[i].parts.every(partDone);
  day.classList.toggle('done',finished);day.classList.toggle('today',!finished&&!current);
  if(!finished&&!current)current=day;
 }
 $('#today').textContent=current?[...current.children].map(x=>x.textContent).join(' · '):'全课已学完';
}
function dayName(c,day){
 const positions=day.parts.map(p=>c.lessons.findIndex(l=>l.id===p.id)+1);
 const [first]=positions,last=positions.at(-1);
 const part=day.parts[0];
 let span='第 '+two(first)+(last!==first?'–'+two(last):'')+' 课';
 if(part.from||part.to<c.lessons[first-1].duration-.1)span+='　'+clock(part.from)+'–'+clock(part.to);
 return span
}
function dayMarkup(c){
 return c.schedule.map((day,i)=>'<button data-day="'+i+'"><span>第 '+two(i+1)+' 天</span><b>'+dayName(c,day)+'</b><small>'+day.minutes+' 分钟</small></button>').join('')
}
function startDay(i){
 const day=course.schedule[i],part=day.parts.find(p=>!partDone(p))||day.parts[0];
 const index=course.lessons.findIndex(l=>l.id===part.id);
 const pos=progress[index].position;
 if(part.from||part.to<course.lessons[index].duration-.1){
  openLesson(index,pos>=part.from&&pos<part.to-.5?pos:part.from,part.to)
 }else openLesson(index)
}
function currentTopic(){
 if(!topics.length||$('#catalog').hidden||lesson)return;
 let i=0;
 while(i<topics.length-1&&topics[i+1].getBoundingClientRect().top<125)i++;
 if(scrollY>4&&innerHeight+scrollY>=document.documentElement.scrollHeight-3)i=topics.length-1;
 if(!nav[i].hasAttribute('aria-current')){
  nav.forEach(a=>a.removeAttribute('aria-current'));nav[i].setAttribute('aria-current','true');
  const n=$('nav');
  if(n.scrollWidth>n.clientWidth)n.scrollLeft+=nav[i].getBoundingClientRect().left-n.getBoundingClientRect().left-n.clientWidth/2+18;
 }
}
addEventListener('scroll',currentTopic,{passive:true});
$('#resume').onclick=()=>{
 const last=course.lessons.findIndex(l=>l.id===get('last'));
 const partial=last>=0&&coverage(progress[last])>0;
 if(partial){
  const segment=course.schedule.flatMap(d=>d.parts).find(p=>p.id===get('last')&&p.from<=progress[last].position&&p.to>progress[last].position+.5);
  openLesson(last,null,segment?.to??null)
 }
 else{const i=plan.findIndex(b=>b.classList.contains('today'));if(i!==-1)startDay(i);else openLesson(0)}
};
$('#files').onclick=function(){
 const on=$('main').classList.toggle('files');
 this.setAttribute('aria-pressed',on);this.querySelector('span').textContent=on?'隐藏原文件名':'显示原文件名'
};
$('#plan').onclick=function(){
 $('#schedule').hidden=!$('#schedule').hidden;
 this.setAttribute('aria-expanded',!$('#schedule').hidden)
};
function renderCatalog(){
 const c=course;
 rate=c.rate;$('#speeds').value=String(rate);
 let groups=[],prior=null;
 for(const [i,l] of c.lessons.entries()){
  if(!prior||prior.title!==l.topic){prior={title:l.topic,items:[],duration:0};groups.push(prior)}
  prior.items.push({l,i});prior.duration+=l.duration
 }
 $('#sections').innerHTML=groups.map((group,index)=>{
  const g=c.guides?.[group.title]||{};
  const head='<div class="dayline"><span>专题 '+two(index+1)+'</span><div>'+svg('clock')+rate+'× 约 '+Math.ceil(group.duration/rate/60)+' 分钟</div></div><h2>'+esc(group.title)+'</h2>';
  const guide='<div class="guide">'+(g.prep?'<p><b>预习</b>'+esc(g.prep)+'</p>':'')+(g.question?'<p><b>思考</b>'+esc(g.question)+'</p>':'')+'</div>';
  const body=group.items.map(({l,i})=>{
   const link=portable?l.file:'/asset/'+c.id+'/'+l.file;
   return '<article data-duration="'+Number(l.duration)+'" data-lesson="'+two(i+1)+'" data-sid="'+esc(l.id)+'"><a href="'+esc(link)+'" title="'+esc(l.title)+'"><span class="dot">'+svg('play')+'</span><span class="index">'+two(i+1)+'</span><span class="name"><span class="label">'+esc(l.title)+'</span>'+(l.summary?'<small class="clips">'+esc(l.summary)+'</small>':'')+'<small class="file">'+esc(l.source||'')+'　'+esc(l.evidence)+'</small></span><time>'+clock(Math.round(l.duration/rate))+'</time><span class="state"></span></a></article>'
  }).join('');
  return '<section id="group'+index+'" data-topic="'+two(index+1)+'">'+head+guide+body+(g.test?'<aside>'+svg('note')+'<b>自测</b><span>'+esc(g.test)+'</span></aside>':'')+'</section>'
 }).join('');
 $('.daybar').hidden=groups.length<2;
 $('nav').innerHTML=groups.map((g,i)=>'<a href="#group'+i+'" aria-label="专题 '+(i+1)+'" title="'+esc(g.title)+'">'+two(i+1)+'</a>').join('');
 $('#courseName').textContent=c.title;document.title=c.title+' · 学习工坊';
 $('#courseTop').innerHTML=svg('book')+esc(c.level)+'<span></span>'+groups.length+' 个专题';
 $('#courseInfo').textContent=c.lessons.length+' 节课　·　'+rate+' 倍速约 '+durationText(Math.ceil(c.lessons.reduce((n,l)=>n+l.duration,0)/(60*rate)))+'　·　每天 '+c.daily+' 分钟内';
 $('#catalogArt').innerHTML=c.cover==='lake'?'<img class="art" alt="" src="'+scene+'">':$('.heroart').innerHTML.replaceAll('id="','id="cat-').replaceAll('url(#','url(#cat-').replaceAll('href="#','href="#cat-');
 $('#plan').innerHTML=svg('calendar')+c.schedule.length+' 天日程'+svg('down');
 $('#plan').setAttribute('aria-expanded','false');$('#schedule').hidden=true;
 $('#schedule p').textContent='按 '+rate+' 倍速规划，预习与自测每天留出 '+c.review+' 分钟。点击日期开始学习。';
 $('#schedule>div').innerHTML=dayMarkup(c);
 $('#footnote').innerHTML='<p>本页用时按 '+rate+' 倍速计算，视频中的时间按原片显示。每遍看过至少 95% 并播至结尾后自动计次。</p>'+
 (c.warnings?.length?'<details><summary>导入说明 · '+c.warnings.length+' 条</summary>'+c.warnings.map(m=>'<p>'+esc(m)+'</p>').join('')+'</details>':'');
 $('main').classList.remove('files');$('#files').querySelector('span').textContent='显示原文件名';$('#files').hidden=restricted||touchPhone;$('#files').setAttribute('aria-pressed','false');
 $('#materials').hidden=!c.materials?.length;
 $('#materials').innerHTML=svg('folder')+'资料 '+(c.materials?.length||0);
 for(const id of ['#toPhone','#export','#editPlan'])$(id).hidden=restricted||touchPhone;
 rows=all('#sections article');topics=all('#sections section');nav=all('nav a');plan=all('#schedule button');
 progress=rows.map(r=>{
  const p=stored(progressKey(r),null);
  return p&&Array.isArray(p.ranges)&&Number.isFinite(p.passes)?p:{passes:0,position:0,ranges:[]}
 });
 rows.forEach((r,i)=>{paintRow(r,i);r.querySelector('a').onclick=e=>{e.preventDefault();openLesson(i)}});
 plan.forEach((btn,i)=>btn.onclick=()=>startDay(i));
 nav.forEach((a,i)=>a.onclick=e=>{e.preventDefault();topics[i].scrollIntoView()});
 refresh();scrollTo(0,0);currentTopic()
}
async function enter(id){
 await flush();
 const record=portable?{course:boot.portable,state:portableState(boot.portable.id)}:await api('course',{id});
 course=record.course;states=record.state||{};
 if(!portable){
  const saved=portableState(id);
  for(const [k,v] of Object.entries(saved)){
   if(k.startsWith('draft-')&&states[k]===undefined)states[k]=v;
   if(k.startsWith('progress-'))try{if(JSON.parse(v).passes>JSON.parse(states[k]||'{"passes":0}').passes)states[k]=v}catch{}
  }
 }
 $('#library').hidden=true;$('#catalog').hidden=false;
 $('#wordmark').hidden=!restricted;$('#toLibrary').hidden=restricted;
 for(const b of all('.importButton'))b.hidden=true;
 renderCatalog();setAvailability()
}
async function showNotebook(){
 show('课程笔记','<p class="helper">正在读取…</p>');
 const c=course;const results=[];
 for(let i=0;i<c.lessons.length;i++){
  const l=c.lessons[i],text=await sendNative('read',{id:l.id,course:c.id});
  if(text)results.push({i,text,title:l.title});
 }
 if(!sheet.open||course!==c||$('#sheetTitle').textContent!=='课程笔记')return;
 content.innerHTML=results.length?results.map(item=>'<div class="entry"><h3>第 '+two(item.i+1)+' 课　'+esc(item.title)+'</h3><p>'+esc(item.text)+'</p></div>').join(''):'<p class="helper">在视频旁写下笔记，点击「存入课程笔记」后，会按课节收录在这里。</p>';
 if(!restricted)action('打开笔记文件夹',()=>api('folder',{id:c.id}));
 if(results.length)action('导出 Markdown',()=>{
  const text='# '+c.title+' · 课程笔记\n'+results.map(item=>'\n## 第 '+two(item.i+1)+' 课　'+item.title+'\n\n'+item.text+'\n').join('');
  if(!restricted)download('/notes/'+c.id,c.title+'-课程笔记.md');else exportText(text,c.title+'-课程笔记.md')
 },true);
}
$('#marks').onclick=()=>showNotebook().catch(e=>inform(e.message));
$('#materials').onclick=()=>{
 show('课程资料','<input class="resourceSearch" type="search" placeholder="搜索 '+course.materials.length+' 份资料" aria-label="按文件名搜索课程资料"><p id="noResources" class="helper" hidden>没有匹配的资料。</p><div class="resources">'+course.materials.map((m,i)=>'<button data-index="'+i+'">'+svg('document')+'<span>'+esc(m.name)+'</span><small>'+sizeText(m.size)+'</small>'+svg('download')+'</button>').join('')+'</div>');
 $('.resourceSearch').oninput=e=>{
  const term=e.target.value.trim().toLowerCase();
  const items=all('.resources button');
  items.forEach(b=>b.hidden=!course.materials[b.dataset.index].name.toLowerCase().includes(term));
  $('#noResources').hidden=items.some(b=>!b.hidden)
 };
 all('.resources button').forEach(b=>b.onclick=()=>{
  const m=course.materials[b.dataset.index];
  download(portable?m.file:'/asset/'+course.id+'/'+m.file,m.name.split('/').at(-1))
 })
}

