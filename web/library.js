const handle=fn=>async(...params)=>{try{await fn(...params)}catch(e){if(sheet.open)inform(e.message);else toast(e.message)}};
const currentTheme=()=>document.documentElement.dataset.theme;
function updateAppbar(){
 setAvailability();
 $('#agents').hidden=restricted||touchPhone;
 $('#agents span').textContent=library.agent?.kind?agentName()+' 已连接':'连接 Agent';
 $('#agents').classList.toggle('linked',!!library.agent?.kind);
 $('[data-mode=chat]').innerHTML=svg('codex')+esc(agentName());
 $('#session').hidden=!library.sharing;
}
async function reloadIndex(){
 library=await api('index');
 if(!restricted)setTheme(library.theme||'pink');
 updateAppbar()
}
function courseTile(item,isDraft){
 const meta=item.count+' 节课　·　'+item.days+' 天'+(item.materials?'　·　'+item.materials+' 份资料':'');
 return '<button class="tile" data-item="'+esc(item.id)+'"><span class="tileart">'+(item.cover==='lake'?'<img alt="" src="'+scene+'">':svg('book'))+'</span>'+
 '<span class="tiletext"><strong>'+esc(item.title)+'</strong><small>'+meta+'</small></span>'+
 (isDraft?'<span class="drafttag">确认计划</span>':'<span class="tileprogress"><span class="track"><span style="width:'+100*item.done/item.count+'%"></span></span><small>'+item.done+' / '+item.count+'</small></span>')+svg('right')+'</button>'
}
async function startCourse(id){
 await enter(id);if(!restricted)localPut('studyloom-recent',id)
}
async function libraryHome(){
 if(restricted)return;
 await flush();await reloadIndex();
 course=null;states={};document.title='学习工坊 · StudyLoom';
 $('#library').hidden=false;$('#catalog').hidden=true;$('#wordmark').hidden=false;$('#toLibrary').hidden=true;
 const recent=library.courses.find(c=>c.id===local('studyloom-recent'))||library.courses.find(c=>c.done<c.count)||library.courses[0];
 $('.importButton').hidden=touchPhone||!recent;
 $('#heroLabel').textContent=recent?'最近学习':'我的学习空间';
 $('#heroTitle').textContent=recent?recent.title:'把课程排进每一天';
 $('#heroText').textContent=recent?recent.count+' 节课　·　'+recent.days+' 天计划　·　已学 '+recent.done+' 节':'导入视频和资料，按自己的节奏看课、做笔记。';
 $('#heroAction').innerHTML=recent?svg('play')+(recent.done===recent.count?'回顾课程':(recent.done||recent.started)?'继续学习':'开始学习'):svg('plus')+'导入课程';
 $('#heroAction').onclick=handle(async()=>{
  if(!recent)return importDialog();
  await startCourse(recent.id);$('#resume').click()
 });
 $('#heroAction').hidden=touchPhone&&!recent;
 $('#tryDemo').hidden=touchPhone||[...library.courses,...library.drafts].some(c=>c.demo);
 $('#draftShelf').hidden=!library.drafts.length||touchPhone;
 $('#drafts').innerHTML=library.drafts.map(c=>courseTile(c,true)).join('');
 $('#totalCourses').textContent=library.courses.length;
 $('#dataFolder').hidden=touchPhone;
 $('#shelf').innerHTML=library.courses.length?library.courses.map(c=>courseTile(c,false)).join(''):'<div class="blank">'+svg('folder')+'<p>还没有课程</p><small>'+(touchPhone?'请在电脑上导入课程。':'拖入课程 ZIP 包、文件夹或视频，也可以先试学示例课。')+'</small></div>';
 for(const b of all('#shelf button'))b.onclick=handle(()=>startCourse(b.dataset.item));
 for(const b of all('#drafts button'))b.onclick=handle(async()=>planDialog((await api('course',{id:b.dataset.item,draft:true})).course,true));
 scrollTo(0,0)
}
$('#toLibrary').onclick=handle(libraryHome);
$('#dataFolder').onclick=handle(()=>api('folder'));
$('.importButton').onclick=()=>importDialog();
$('#tryDemo').onclick=handle(async()=>runJob(await api('demo'),c=>planDialog(c,true),libraryHome));
function settingsDialog(returnTo){
 const a=library.agent||{},choices=[...(library.codex?[['codex','Codex']]:[]),...(library.custom?[['custom',library.custom]]:[]),['local','本机模型接口']];
 const back=()=>{if(returnTo)returnTo();else closeSheet()};
 show('连接 Agent','<p class="helper">按需开启。断开后仍可看课、记笔记和安排日程。</p>'+
 '<label>我的 Agent<select id="provider">'+choices.map(([id,name])=>'<option value="'+id+'" '+(a.kind===id?'selected':'')+'>'+esc(name)+'</option>').join('')+'</select></label>'+
 '<div id="localForm"><label>兼容接口地址<input id="endpoint" value="'+esc(a.endpoint||'http://127.0.0.1:11434/v1')+'"></label><label>模型名称<input id="model" placeholder="填写本机模型名" value="'+esc(a.model||'')+'"></label></div>'+
 '<p class="helper" id="agentHint"></p><div class="checks">'+
 '<label><input type="checkbox" id="useChat" '+(!a.kind||a.chat?'checked':'')+'>学习时提问</label><label><input type="checkbox" id="usePlan" '+(!a.kind||a.plan?'checked':'')+'>生成课程计划</label></div>'+
 '<p class="subtle">测试只发送一条连接问候。提问时发送问题和本轮最近对话。课程分析需另行确认。使用在线服务可能产生费用。</p>'+
 '<details><summary>如何接入自己的 Agent？</summary><p>可选择已登录的 Codex，或填写本机兼容接口。自定义命令需先通过 studyloom agent custom 注册，详见使用说明。</p></details>');
 const selector=$('#provider');
 selector.onchange=()=>{
  $('#localForm').hidden=selector.value!=='local';
  $('#agentHint').textContent=selector.value==='local'?'仅连接本机的 /v1 接口，不需要在这里填写密钥。':selector.value==='codex'?'使用这台电脑上已登录的 Codex，回答由线上服务生成。':'通过你在本机注册的程序处理，请确认你信任该程序。'
 };selector.onchange();
 if(a.kind)action('断开连接',async()=>{await api('disconnect');await reloadIndex();back()});
 action('测试并连接',async()=>{
  const agent={kind:selector.value,chat:$('#useChat').checked,plan:$('#usePlan').checked,endpoint:$('#endpoint').value.trim(),model:$('#model').value.trim()};
  if(!agent.chat&&!agent.plan)return inform('请至少选择一项用途。');
  const ctrl=new AbortController();
  closeHandler=()=>{ctrl.abort();if(returnTo){returnTo();return false}};
  inform('正在测试，请稍候…');
  try{await api('connect',{agent},{signal:ctrl.signal});closeHandler=null;await reloadIndex();back();toast(agentName()+' 已连接')}
  catch(e){if(e.name!=='AbortError')inform(e.message)}
 },true,'connect');
 if(returnTo)closeHandler=()=>{returnTo();return false}
}
$('#agents').onclick=()=>settingsDialog();

async function dropFiles(dt){
 const entries=[...dt.items].map(item=>item.webkitGetAsEntry?.()).filter(Boolean);
 if(!entries.length)return fileList(dt.files);
 const out=[];
 async function scan(entry,prefix){
  if(entry.isFile){
   const file=await new Promise((ok,no)=>entry.file(ok,no));out.push({file,name:prefix+entry.name});
  }else if(entry.isDirectory){
   const reader=entry.createReader();
   while(true){
    const batch=await new Promise((ok,no)=>reader.readEntries(ok,no));
    if(!batch.length)break;
    for(const child of batch)await scan(child,prefix+entry.name+'/')
   }
  }
 }
 for(const e of entries)await scan(e,'');
 return out
}
function fileList(files){return [...files].map(file=>({file,name:file.webkitRelativePath||file.name}))}
function importDialog(initial=[]){
 let selection=[];
 show('导入课程','<div class="drop">'+svg('upload')+'<h3>把文件拖到这里</h3><p>ZIP 压缩包、视频、同名字幕与配套资料</p>'+
 '<div class="rowcta"><button class="secondary" id="pick">选择文件</button><button class="secondary" id="dir">选择文件夹</button></div>'+
 '<input type="file" multiple hidden id="filePick"><input type="file" webkitdirectory multiple hidden id="folderPick"></div>'+
 '<label>课程名称<input id="importTitle" maxlength="80" placeholder="选择文件后自动填写"></label>'+
 (library.speech?'<label class="check"><input type="checkbox" id="speech" checked>没有字幕时，在本机转写音轨</label>':'')+
 '<p class="subtle">文件会复制到本机课程库。'+(library.speech?'较长的音轨需要更多时间。':'无字幕时先按文件名排序。可通过 CLI 配置本机转写。')+' 不会自动发送给 Agent。</p>');
 function select(files){
  if(!files.length)return;
  selection=files;
  $('.drop h3').textContent=files.length===1?files[0].file.name:'已选择 '+files.length+' 个文件';
  $('.drop p').textContent=sizeText(files.reduce((s,i)=>s+i.file.size,0))+'　·　点击下方按钮可重新选择';
  const folder=files[0].name.split('/')[0];
  $('#importTitle').value=files.length>1&&!files[0].name.includes('/')?'我的课程':folder.replace(/\.[^.]+$/,'');
  inform()
 }
 $('#pick').onclick=()=>$('#filePick').click();$('#dir').onclick=()=>$('#folderPick').click();
 for(const el of all('.drop input'))el.onchange=()=>select(fileList(el.files));
 $('.drop').ondrop=handle(async e=>{e.preventDefault();e.stopPropagation();select(await dropFiles(e.dataTransfer))});
 select(initial);
 action('取消',closeSheet);
 action('解析课程',async()=>{
  if(!selection.length)return inform('请选择课程压缩包或视频。');
  const form=new FormData();
  form.append('title',$('#importTitle').value.trim());
  form.append('speech',$('#speech')?.checked?'yes':'no');
  for(const item of selection){form.append('name',item.name);form.append('file',item.file,item.file.name)}
  const xhr=new XMLHttpRequest();
  show('导入课程','<p class="helper">正在复制到本机…</p><progress max="1" value="0"></progress>');
  const cancel=()=>{xhr.abort();importDialog(selection);return false};
  closeHandler=cancel;action('取消导入',cancel);
  xhr.open('POST','/api/upload');xhr.setRequestHeader('X-StudyLoom','1');
  xhr.upload.onprogress=e=>{if(e.lengthComputable&&$('progress'))$('progress').value=e.loaded/e.total};
  const fail=msg=>{importDialog(selection);inform(msg||'导入中断，请检查文件后重试。')};
  xhr.onerror=()=>fail();
  xhr.onload=()=>{
   let result;try{result=JSON.parse(xhr.responseText)}catch{return fail()}
   if(xhr.status!==200)return fail(result?.error);
   runJob(result,c=>planDialog(c,true),()=>importDialog(selection))
  };xhr.send(form)
 },true,'parse')
}
if(!restricted&&!touchPhone){
 document.addEventListener('dragover',e=>{if(e.dataTransfer.types.includes('Files'))e.preventDefault()});
 document.addEventListener('drop',handle(async e=>{
  e.preventDefault();if(sheet.open||lesson||!e.dataTransfer.files.length)return;
  importDialog(await dropFiles(e.dataTransfer))
 }))
}
async function runJob(id,done,cancel){
 show('正在处理','<p class="helper" id="jobtext">正在准备…</p><progress></progress>');
 let stopped=false;
 const stop=()=>{stopped=true;api('cancel',{id}).catch(()=>{});closeHandler=null;closeSheet();cancel();return false};
 closeHandler=stop;action('取消',stop);
 try{
  while(!stopped){
   const job=await api('job',{id});if(stopped)return;
   if(job.done){
    closeHandler=null;if(job.error)throw Error(job.error);
    return done(job.result)
   }
   $('#jobtext').textContent=job.text+(job.total?'　'+job.current+' / '+job.total:'');
   if(job.total){$('progress').max=job.total;$('progress').value=Math.max(job.current-1,.1)}
   await wait(600)
  }
 }catch(e){
  if(stopped)return;
  show('处理未完成','<p class="helper">'+esc(e.message)+'</p>');
  action('返回',()=>{closeSheet();cancel()},true)
 }
}

function planDialog(original,draft,backup=null){
 let c=structuredClone(original),timer=null,revision=0;
 const missing=c.lessons.filter(l=>l.evidence==='文件名').length;
 const total=c.lessons.length;
 const support=!!library.agent?.plan;
 const reopen=()=>planDialog(c,draft,backup);
 show(draft?'确认学习计划':'调整学习计划',
 '<div class="coursefields"><label>课程名称<input id="courseTitle" maxlength="80" value="'+esc(c.title)+'"></label>'+
 '<label>学习目标<input id="goal" maxlength="240" placeholder="例如，能独立完成一幅作品" value="'+esc(c.goal)+'"></label>'+
 '</div><div class="timefields"><label>当前基础<input maxlength="30" id="level" value="'+esc(c.level)+'"></label>'+
 '<label>每天可用（分钟）<input id="daily" type="number" min="5" max="720" value="'+c.daily+'"></label>'+
 '<label>其中预习自测<input id="review" type="number" min="0" value="'+c.review+'"></label>'+
 '<label>观看倍速<select id="rate">'+[1,1.5,2].map(x=>'<option value="'+x+'" '+(c.rate===x?'selected':'')+'>'+x+'×</option>').join('')+'</select></label></div>'+
 '<div class="planSummary"><div><h3 id="previewTitle"></h3><p id="timeInfo"></p></div><button id="autoPlan" class="secondary">'+svg('codex')+(support?'用 '+esc(agentName())+' 规划':'连接 Agent 规划')+'</button></div>'+
 '<details class="dayDetails"><summary>查看每日日程</summary><div id="previewDays"></div></details>'+
 (c.warnings?.length?'<details class="warn"><summary>查看 '+c.warnings.length+' 条导入提醒</summary>'+c.warnings.map(s=>'<p>'+esc(s)+'</p>').join('')+'</details>':'')+
 (missing?'<p class="warn">'+missing+' 节只有文件名，缺少字幕或转写，请核对标题和归类。</p>':'')+
 '<div class="orderHead"><h3>观看顺序</h3><span>可以修改标题、专题和顺序</span></div><div id="order"></div>'+
 (draft?'<button id="discard">丢弃这份导入草稿</button>':''),'wide');
 const repaint=()=>{
  $('#previewTitle').textContent=total+' 节课　·　'+c.schedule.length+' 天学完';
  $('#timeInfo').textContent=c.rate+' 倍速，每天最多 '+Math.max(...c.schedule.map(d=>d.minutes))+' 分钟，含预习自测。';
  $('#previewDays').innerHTML=dayMarkup(c).replaceAll('<button ','<div ').replaceAll('</button>','</div>')
 };
 function sync(){
  for(const k of ['daily','review','rate'])c[k]=Number($('#'+k).value);
  for(const k of ['level','goal'])c[k]=$('#'+k).value;
  c.title=$('#courseTitle').value
 }
 function refreshPreview(){
  sync();clearTimeout(timer);const ticket=++revision;
  $('#previewTitle').textContent='正在重新计算…';
  timer=setTimeout(async()=>{
   try{
    const preview=await api('preview',{course:c,draft});
    if(ticket!==revision||!sheet.open)return;
    c.schedule=preview.schedule;repaint();inform()
   }catch(e){if(ticket===revision){inform(e.message);$('#previewTitle').textContent='请检查计划设置'}}
  },220)
 }
 function ordered(){
  $('#order').innerHTML=c.lessons.map((l,i)=>'<div class="orderline"><b>'+two(i+1)+'</b><div class="fields"><input aria-label="第 '+(i+1)+' 课标题" maxlength="120" value="'+esc(l.title)+'"><input aria-label="第 '+(i+1)+' 课专题" maxlength="64" value="'+esc(l.topic)+'"><small>'+clock(l.duration)+'　·　'+esc(l.evidence)+'　·　'+esc(l.source)+'</small>'+
   (l.summary?'<details><summary>内容摘要</summary><p>'+esc(l.summary)+'</p></details>':'')+
   '</div><div class="move"><button '+(i===0?'disabled':'')+' aria-label="上移">'+svg('up')+'</button><button '+(i===total-1?'disabled':'')+' aria-label="下移">'+svg('down')+'</button></div></div>').join('');
  all('.orderline').forEach((el,i)=>{
   el.querySelectorAll('input').forEach((input,j)=>input.oninput=()=>{c.lessons[i][j?'topic':'title']=input.value;refreshPreview()});
   el.querySelectorAll('button').forEach((button,j)=>button.onclick=()=>{
    const other=i+(j?1:-1);
    [c.lessons[other],c.lessons[i]]=[c.lessons[i],c.lessons[other]];
    ordered();refreshPreview();all('.orderline')[other].scrollIntoView({block:'nearest'})
   })
  })
 }
 ordered();repaint();
 for(const input of all('.timefields input,.timefields select,.coursefields input'))input.oninput=refreshPreview;
 const endEdits=()=>{sync();clearTimeout(timer);revision++};
 const back=()=>{
  endEdits();
  if(JSON.stringify(c)!==JSON.stringify(original)||backup){
   show('保留这次修改？','<p class="helper">'+(draft?'保存草稿后，可以从课程库继续确认。':'保存后按新的学习计划显示。')+'</p>');
   closeHandler=()=>{reopen();return false};
   action('继续编辑',reopen);action('放弃修改',async()=>{closeHandler=null;closeSheet();if(draft)await libraryHome()});
   action(draft?'保存草稿':'保存计划',async()=>{
    await api(draft?'keep':'commit',{course:c,draft});closeHandler=null;closeSheet();
    if(draft)await libraryHome();else await startCourse(c.id)
   },true);return false
  }
  if(draft)handle(libraryHome)()
 };
 closeHandler=back;
 if(draft)$('#discard').onclick=()=>{
  endEdits();show('丢弃这份草稿？','<p class="helper">仅删除本次导入的副本。原始文件会保留。</p>');
  action('返回',reopen);action('丢弃草稿',async()=>{await api('discard',{id:c.id});closeSheet();await libraryHome()},true)
 };
 $('#autoPlan').onclick=handle(async()=>{
  endEdits();
  if(!support)return settingsDialog(reopen);
  const estimate=await api('preview',{course:c,draft});c.schedule=estimate.schedule;
  show('用 '+agentName()+' 规划','<p class="helper">根据你的目标和基础调整课序、归纳专题，生成预习提示和自测题。结果先供你检查。</p>'+
  '<label>分析范围<select id="reading"><option value="fast">快速规划 · 每课最多 2,400 字</option><option value="full">逐段分析 · 全部可用字幕与转写</option></select></label>'+
  '<p id="disclosure" class="subtle"></p>'+
  (c.materials?.length?'<label class="check"><input id="includeRefs" type="checkbox">附上配套资料节选（合计最多 4,000 字）</label>':'')+
  (missing?'<p class="warn">'+missing+' 节没有可供分析的文字，保留原题。</p>':''));
  const disclosure=()=>{
   const full=$('#reading').value==='full';
   $('#disclosure').textContent='将向 '+agentName()+' 发送课程名称、学习设置、每课标题、分组、时长和'+(full?'全部可用文字。长课分段处理，会增加耗时和用量。':'每课最多 2,400 字的字幕或转写节选。')+'不发送视频、笔记和对话。'
  };
  $('#reading').onchange=disclosure;disclosure();
  closeHandler=()=>{reopen();return false};
  action('返回',reopen);
  action('发送并生成',async()=>{
   const id=await api('plan',{course:c,draft,full:$('#reading').value==='full',materials:!!$('#includeRefs')?.checked});
   await runJob(id,result=>planDialog(result,draft,c),reopen)
  },true,'allowPlan')
 });
 if(backup)action('撤回生成结果',()=>planDialog(backup,draft));
 if(draft)action('保存草稿',async()=>{
  endEdits();await api('keep',{course:c});closeHandler=null;closeSheet();await libraryHome();toast('已存入待确认的课程')
 },false,'keepDraft');
 else action('取消',closeSheet);
 action(draft?'确认入库':'保存计划',async()=>{
  endEdits();const result=await api('commit',{course:c,draft});
  closeHandler=null;closeSheet();await reloadIndex();await startCourse(result.id)
 },true,'commit')
}
$('#editPlan').onclick=()=>planDialog(course,false);
$('#export').onclick=()=>{
 show('导出独立学习网页','<p class="helper">'+esc(course.title)+'　·　'+course.lessons.length+' 节视频，约 '+sizeText(course.bytes)+'</p>'+
 '<p>解压 ZIP 后打开 index.html，即可离线学习。包含课程信息、学习目标、摘要、计划和视频。笔记与进度单独保存在浏览器中。</p>'+
 (course.materials?.length?'<label class="check"><input id="packMaterials" type="checkbox">包含 '+course.materials.length+' 份配套资料</label>':'')+
 '<p class="subtle">不会导出你的笔记、进度、问答或 Agent 设置。请仅分享有权分发的课程。</p>');
 action('取消',closeSheet);
 action('导出 ZIP',()=>{
  const link='/export/'+course.id+'?theme='+currentTheme()+'&materials='+($('#packMaterials')?.checked?'1':'0');
  closeSheet();download(link,course.title+'-学习网页.zip')
 },true,'downloadZip')
};
let sharing=null;
async function stopSharing(){
 await api('unshare');sharing=null;library.sharing='';updateAppbar();closeSheet();toast('手机连接已关闭')
}
function showPairing(){
 const active=library.sharing;
 const same=sharing&&sharing.id===active;
 show('手机学习',same?'<div class="pairing"><img alt="手机连接地址" src="'+esc(sharing.qr)+'"><div><h3>用手机相机扫码</h3><p>连接同一 Wi-Fi，输入一次性连接码</p><strong>'+esc(sharing.code)+'</strong><small>'+esc(sharing.url)+'</small></div></div><p class="subtle">保持电脑开机和应用运行。连接最长持续 2 小时。换设备时请关闭后重新开启。</p>':'<p>手机连接已开启。若需新的连接码，请关闭后重新开启。</p>');
 action('关闭连接',stopSharing);action('完成',closeSheet,true)
}
$('#session').onclick=showPairing;
$('#toPhone').onclick=()=>{
 if(library.sharing===course.id)return showPairing();
 show('在手机上学习','<p class="helper">同一 Wi-Fi 下，可在一台手机上播放「'+esc(course.title)+'」，读写这门课的笔记与进度。</p>'+
 '<p>手机端只提供视频和笔记。其他课程、问答和 Agent 设置不会开放。电脑需要保持开机。</p>'+
 '<p class="subtle">连接最长 2 小时，使用未加密的局域网 HTTP。请只在可信的私人网络中开启。'+(library.sharing?'开启后会关闭上一门课的手机连接。':'')+'</p>');
 action('取消',closeSheet);
 action('开启手机连接',async()=>{
  sharing={...await api('share',{id:course.id,theme:currentTheme()}),id:course.id};
  library.sharing=course.id;updateAppbar();showPairing();
  const issued=sharing;
  setTimeout(()=>{if(sharing===issued){sharing=null;library.sharing='';updateAppbar()}},7200000)
 },true)
};
function pairDialog(){
 show('连接课程','<p class="helper">在电脑的「手机学习」窗口中查看 8 位连接码。</p><label>一次性连接码<input id="pairCode" autocomplete="one-time-code" inputmode="numeric" maxlength="8" placeholder="输入 8 位数字"></label>','pairOnly');
 closeHandler=()=>false;
 action('进入课程',async()=>{
  const code=$('#pairCode').value.trim();if(!/^\d{8}$/.test(code))return inform('请输入 8 位数字。');
  await api('pair',{code});closeHandler=null;closeSheet();await bootApp()
 },true,'pair');
 $('#pairCode').onkeydown=e=>{if(e.key==='Enter')$('#pair').click()}
}
async function bootApp(){
 setAvailability();
 if(portable){await enter(boot.portable.id);return}
 if(!paired)return libraryHome();
 try{
  library=await api('index');setTheme(local('studyloom-theme')||library.theme);
  await enter(library.paired)
 }catch(e){if(e.status===401)pairDialog();else throw e}
}
bootApp().catch(e=>{
 show('无法打开课程','<p class="helper">'+esc(e.message)+'</p>');
 action('重试',()=>location.reload(),true)
});

// Refresh a shared course while its catalog is visible. An open player keeps its own draft.
let syncing=false;
async function syncCatalog(){
 if(syncing||portable||document.hidden||sheet.open||lesson||!course||(!paired&&!library.sharing))return;
 const selected=course;
 syncing=true;
 try{
  await flush();
  const record=await api('course',{id:selected.id});
  if(course!==selected||lesson||sheet.open)return;
  if(record.course.rev!==course.rev){
   const offset=scrollY;await enter(course.id);scrollTo(0,offset);return
  }
  const next=record.state||{};
  for(const [i,r] of rows.entries()){
   const k=progressKey(r);
   if(next[k]&&next[k]!==states[k]){
    const value=JSON.parse(next[k]);
    if(value.passes>=progress[i].passes){states[k]=next[k];progress[i]=value;paintRow(r,i)}
   }
   const key='draft-'+r.dataset.sid;
   if(next[key]===undefined)delete states[key];else states[key]=next[key]
  }
  if(next.last)states.last=next.last;
  refresh()
 }catch(e){
  if(paired&&e.status===401)toast('手机连接已结束，请在电脑上重新开启。')
 }finally{syncing=false}
}
if(!portable){
 addEventListener('focus',syncCatalog);
 setInterval(syncCatalog,5000)
}
