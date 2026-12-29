const storeFiles=[
  ['files','docs/订单导出.md','file','# 订单列表导出 CSV\n\n## 功能范围\n\n导出订单列表时，沿用当前筛选条件和排序。\n\n## 导出字段\n\n- 订单编号\n- 下单时间\n- 实付金额\n- 订单状态\n\n## 验收条件\n\n没有匹配订单时，保留表头并显示提示。\n中文字段用表格应用打开时显示正常。'],
  ['image','assets/welcome.svg','image'],
  ['audio','assets/完成提示.wav','sound'],
  ['video','assets/导出进度.webm','video'],
  ['binary','dist/导出示例.zip','cube'],
  ['files','src/export.ts','braces','export function exportRows(orders: Order[]) {\n  return orders.map(order => [\n    order.id,\n    order.createdAt,\n    order.amount,\n    order.status,\n  ])\n}\n'],
  ['files','README.md','file','# 云舟商城\n\n## 开发\n\nnpm run dev\n\n## 测试\n\nnpm test'],
]
const examples={
  docs:[['安装指南','安装文档站','运行 npm ci 安装依赖，再执行 npm run dev 启动预览。','浏览器打开终端显示的本机地址。'],['navigation',"export const sections = ['安装指南','配置参考','常见问题']"]],
  components:[['输入框','输入框错误状态','在对应输入框下方显示错误信息。','修正内容后重新校验，保留已经填写的内容。'],['fields',"export const fieldStates = ['default', 'focus', 'error']"]]
}
function filesFor(s){
  if(s.projectKind==='store')return storeFiles
  if(s.projectKind==='new')return []
  const [[file,title,body,check],[module,source]]=examples[s.projectKind]
  return [
    ['files','docs/'+file+'.md','file','# '+title+'\n\n## 使用方式\n\n'+body+'\n\n## 检查结果\n\n'+check],
    storeFiles[1],storeFiles[2],['video','assets/进度示例.webm','video'],['binary','dist/示例.zip','cube'],
    ['files','src/'+module+'.ts','braces',source+'\n'],
    ['files','README.md','file','# '+s.project+'\n\n'+body]
  ]
}
const fileKey=n=>'file-'+n
const fileName=entry=>entry[1].split('/').at(-1)
const markdownPreview=text=>text.split('\n').map(l=>l.startsWith('# ')?'<h2>'+esc(l.slice(2))+'</h2>':l.startsWith('## ')?'<h3>'+esc(l.slice(3))+'</h3>':l.startsWith('- ')?'<p class="fs-list">'+esc(l.slice(2))+'</p>':'<p>'+esc(l)+'</p>').join('')
function filePage(id,v,s){
  const projectFiles=filesFor(s)
  if(!projectFiles.length)return title('项目文件')+`<div class="fs-layout"><aside class="fs-tree"><h3>${esc(s.project)}</h3><p class="muted small">目录为空</p></aside><div class="fs-open stack">${icon('folder',36)}<h2>还没有文件</h2><p class="mono">${esc(s.projectPaths[s.project])}</p>${btn('返回看板','board','left')}</div></div>`
  const ix=id==='files'?(s.fIndex||0):projectFiles.findIndex(x=>x[0]===id)
  const entry=projectFiles[ix]
  const saved=s.fileSaved??={}
  const contents=i=>s.inputs[fileKey(i)]??saved[fileKey(i)]??projectFiles[i][3]
  const dirty=i=>contents(i)!==(saved[fileKey(i)]??projectFiles[i][3])
  const opened=s.fileDirs??={docs:true,assets:true,src:true,dist:true}
  function item([page,path,glyph],i,tab=false){
    return `<button class="${tab?'fs-tab':'fs-node'}" data-open-file="${i}" ${i===ix?'aria-current="true"':''}>${icon(glyph,16)}<span>${esc(fileName(projectFiles[i]))}</span><i aria-label="未保存" ${dirty(i)?'':'hidden'}></i></button>`
  }
  const tree=Object.keys(opened).map(folder=>{
    const indices=projectFiles.map((t,i)=>t[1].startsWith(folder+'/')?i:-1).filter(i=>i>=0)
    return `<section><button class="fs-folder" aria-expanded="${opened[folder]}" data-fs-dir="${folder}">${icon(opened[folder]?'down':'right',14)}${icon('folder',16)}${folder}</button><div ${opened[folder]?'':'hidden'}>${indices.map(i=>item(projectFiles[i],i)).join('')}</div></section>`
  }).join('')+item(projectFiles.at(-1),projectFiles.length-1)
  const folders=`<aside class="fs-tree" data-scroll="tree"><div class="row spread"><h3>${v==='c'?'目录':'项目目录'}</h3><button data-fs-refresh class="btn square mini ghost" aria-label="刷新目录">${icon('refresh',16)}</button></div>${tree}</aside>`
  let body
  if(!entry)body=`<div class="fs-open stack">${icon('folder',36)}<h2>选择要打开的文件</h2><div class="row">${item(projectFiles[0],0,true)}${item(projectFiles[1],1,true)}</div></div>`
  else {
    const name=fileName(entry)
    const key=fileKey(ix),draft=contents(ix)
    const size={image:'SVG 图像',audio:'WAV 音频',video:'WebM 视频',binary:'ZIP 压缩包',files:'UTF-8 文本'}[id]
    const markdown=entry[1].endsWith('.md')
    const mode=markdown?s.fRead||(['c','e'].includes(v)?'分栏':'编辑'):'编辑'
    const download=`<a download="${name}" class="btn square ghost" aria-label="下载文件" title="下载文件" href="${media[id]||'data:text/plain;charset=utf-8,'+encodeURIComponent(draft||'')}">${icon('download',17)}</a>`
    const controls=id==='files'?`<small class="fs-status">${dirty(ix)?'未保存':'已保存'}</small><button title="Ctrl / ⌘ + S" data-save-file="${ix}" class="btn primary mini" ${dirty(ix)?'':'disabled'}>${icon('save',15)} 保存</button>`:id==='image'?choice('fScale',['适应窗口','原尺寸']):''
    const header=`<div class="fs-head"><b title="${entry[1]}">${esc(entry[1])}</b>${controls}${download}</div>`
    const read=markdown?choice('fRead',['编辑','分栏','预览'],mode):''
    const lines=draft?.split('\n').length||0
    const footer=`<footer class="fs-foot"><small class="mono">${size}</small>${id==='files'?`<small data-count>${lines} 行</small>${read}`:''}</footer>`
    const preview=markdown?`<div class="fs-md" data-md-preview>${markdownPreview(draft)}</div>`:''
    const editor=`<div class="fs-editor">${['b','a','d'].includes(v)?`<pre class="fs-numbers" aria-hidden="true">${Array.from({length:lines},(_,i)=>i+1).join('\n')}</pre>`:''}<textarea name="${esc(key)}" wrap="${v==='c'?'soft':'off'}" data-editor aria-label="文件内容" spellcheck="false">${esc(draft)}</textarea></div>`
    let content
    if(id==='files')content=mode==='预览'?preview:mode==='分栏'?`<div class="fs-split">${editor}${preview}</div>`:editor
    else if(id==='image')content=`<img class="${s.fScale==='原尺寸'?'actual':''}" alt="欢迎插图" src="${media.image}">`
    else if(id==='audio')content=`<div class="fs-player stack"><div class="fs-wave" aria-hidden="true">${Array.from({length:62},(_,i)=>`<i style="height:${Math.round(6+Math.abs(Math.sin(i*2.4))*85*Math.exp(-i/24))}%"></i>`).join('')}</div><h2>${name}</h2><audio aria-label="完成提示音" controls src="${media.audio}"></audio></div>`
    else if(id==='video')content=`<video aria-label="导出进度" controls preload="metadata" muted src="${media.video}"></video>`
    else content=`<div class="fs-open stack">${icon('cube',42)}<h2>暂不支持预览压缩包</h2><a class="btn" download="${name}" href="${media.binary}">${icon('download',17)}下载后查看</a></div>`
    body=header+`<div class="fs-preview ${id}">${content}</div>`+footer
  }
  const recently=[...new Set([ix,...s.recent||[0,5,1]])].filter(n=>n>=0).slice(0,5)
  const openFiles=v==='b'?`<div class="fs-tabs">${recently.map(i=>item(projectFiles[i],i,true)).join('')}</div>`:''
  const hide=s.fsFold==='1'
  const focus=btn(hide?'显示目录':'收起目录','@fsFold='+(hide?'0':'1'),'dock','mini')
  const linkedTask=s.tasks.find(t=>t.id===128)
  const side=v==='d'&&entry?`<aside class="fs-inspect stack"><h3>所在位置</h3><p class="mono">${esc(s.project)}<br>${esc(entry[1])}</p>${linkedTask&&entry[1].includes('导出')?'<h3>相关任务</h3>'+taskAction(linkedTask,'task','#128 '+esc(linkedTask.title),'wb-view'):''}${btn('返回看板','board','board','mini')}</aside>`:''
  const banner=v==='c'?title(entry?fileName(entry):'项目文件',focus):title('项目文件',focus)
  return `<div class="fs-page">${banner}<div class="fs-layout ${hide?'folded':''}">${hide?'':folders}<section class="fs-body">${openFiles}${body}</section>${side}</div></div>`
}
document.addEventListener('click',e=>{
  const b=e.target.closest('button')
  if(!b)return
  const d=b.dataset
  if(d.fsDir){
    const folder=$('[data-fs-dir="'+d.fsDir+'"]')
    state.fileDirs[d.fsDir]=!state.fileDirs[d.fsDir]
    folder.setAttribute('aria-expanded',state.fileDirs[d.fsDir])
    folder.nextElementSibling.hidden=!state.fileDirs[d.fsDir]
  }
  if(d.fsRefresh!==undefined){paint();notice('目录已刷新')}
  if(d.openFile!==undefined){
    const i=Number(d.openFile)
    state.recent=[...new Set([i,...(state.recent||[0,5,1])])].slice(0,5)
    const page=filesFor(state)[i][0]
    if(page==='files')state.fIndex=i
    go(page)
  }
  if(d.saveFile!==undefined){
    const key=fileKey(d.saveFile)
    state.fileSaved[key]=state.inputs[key]; paint();notice('示例文件已保存')
  }
})
document.addEventListener('input',e=>{
  if(!e.target.matches('[data-editor]'))return
  const el=e.target,i=+($('[data-save-file]').dataset.saveFile)
  const dirty=el.value!==(state.fileSaved[el.name]??filesFor(state)[i][3])
  $('.fs-status').textContent=dirty?'未保存':'已保存'
  $('[data-save-file]').disabled=!dirty
  for(const mark of document.querySelectorAll(`[data-open-file="${i}"] i`))mark.hidden=!dirty
  if($('[data-md-preview]'))$('[data-md-preview]').innerHTML=markdownPreview(el.value)
  const lines=el.value.split('\n').length
  $('[data-count]').textContent=lines+' 行'
  if($('.fs-numbers'))$('.fs-numbers').textContent=Array.from({length:lines},(_,i)=>i+1).join('\n')
  $('a[download]').href='data:text/plain;charset=utf-8,'+encodeURIComponent(el.value)
})
document.addEventListener('scroll',e=>{
  if(e.target.matches?.('[data-editor]')&&$('.fs-numbers'))$('.fs-numbers').scrollTop=e.target.scrollTop
},true)
document.addEventListener('keydown',e=>{
  if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='s'&&$('[data-save-file]')){
    e.preventDefault();$('[data-save-file]').click()
  }
})
