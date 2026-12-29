// 从控件样例回看完整表单时，直接打开包含该字段的节点。
const nodeExamples={
  format:'展示信息',eventType:'事件',source:'事件',beforeStatus:'事件',afterStatus:'事件',operation:'事件',
  command:'执行项目命令',agent:'读取代理配置',by:'搜索项目文件',diff:'展示差异',end:'主动结束',
  symbol:'格式化文本',mcp:'调用MCP工具',tool:'调用MCP工具',schema:'调用MCP工具',
  numeric:'算术运算',math:'算术运算',property:'提取属性',shape:'提取属性',constant:'文本常量',
  item:'构造数组',candidate:'请求选择',checkType:'是否提供',dataType:'条件选择',inType:'转换类型',outType:'转换类型'
}
function openExample(key,target){
  if(key==='outlets')Object.assign(state,{flBP:0,flNode:2,flEdge:null,flConfig:null,flZoom:100,flPan:[0,0]})
  if(target==='nodeConfig'){
    state.flConfig=nodeExamples[key]||'调用代理'
    if(state.flConfig==='事件'){
      state.flEvent=key==='operation'?'操作事件':'任务事件'
      state.flChange='状态变化'
    }
  }
  if(target==='conditions'){
    state.flMode=({result:'查找元素',order:'数组排序',remove:'移除元素',matchType:'多路分支',field:'筛选数组'})[key]||'判断'
    state.flPredicate='组合条件'
  }
}
// 和现版画布一致，执行引脚在标题区按方向分别居中；数据引脚从标题底部另起一列。
// 引脚仍用原数组下标标识，因此拖动、连线、分组和只读查看都能使用相同的坐标。
function flowPortType(label) {
  if (['执行','成功','失败','继续','取消','真','假','通过','未通过','执行失败','确认','拒绝','接受修改','继续修改','其他','分支 1','分支 2'].includes(label)) return '执行'
  if (['任务','目标任务','参考任务','变更后'].includes(label)) return '任务'
  if (['候选项','建议'].includes(label)) return '数组'
  if (['输入','输出'].includes(label)) return '数据'
  if (label.includes('代理')) return '代理'
  if (['条件','是否完成'].includes(label)) return '逻辑'
  if (label==='退出码') return '整数'
  if (label==='会话') return '会话'
  return '文本'
}
function flowNodeLayout(n) {
  const width = n.width || 238
  const sides = [n.inputs,n.outputs].map((labels,side) => {
    const pins=labels.map((label,index) => ({label,index,right:!!side,x:side?width:0,type:flowPortType(label)}))
    return {pins,exec:pins.filter(p=>p.type==='执行'),data:pins.filter(p=>p.type!=='执行')}
  })
  const head = Math.max(54,8+28*Math.max(...sides.map(side=>side.exec.length)))
  const rows = Math.max(...sides.map(side=>side.data.length))
  for (const side of sides) {
    side.exec.forEach((p,i)=>p.y=(head-(side.exec.length-1)*28)/2+i*28)
    side.data.forEach((p,i)=>p.y=head+26+i*32)
  }
  return {width,head,height:head+(rows?20+rows*32:0),sides}
}

// 值按钮独立于引脚，点击按钮不会开始拖线。已接线的输入显示来源，保留原默认值。
function flowInputButton(pin,value,attrs,source='') {
  const session=pin.type==='会话'
  const text=source || (session ? attrs?'连接':'未连接' : value ?? (attrs?'＋':'未设置'))
  const hint=pin.label+'，'+(source?'来自 '+source:session?'仅可连接会话输出':value ?? (attrs?'设置默认值':'未设置默认值'))
  const style=source?'source':!session&&value==null&&attrs?'empty':''
  return `<button type="button" class="fl-input-value ${style}" title="${esc(hint)}" aria-label="${esc(hint)}" ${attrs||'disabled'}>${esc(text)}</button>`
}

function flowEditValue(pin,value,apply) {
  const {label,type}=pin
  const options=type==='代理'?['跟随项目','功能开发','代码审查']:type==='逻辑'?['是','否']:
    type==='任务'?state.tasks.map(t=>'#'+t.id+' '+t.title):null
  const control=options ? `<div class="choice">${options.map(name=>`<button type="button" aria-pressed="${name===value}">${esc(name)}</button>`).join('')}</div>` :
    type==='数组' ? `<textarea rows="3" placeholder="每行填写一项">${esc(value)}</textarea>` :
      `<input ${type==='整数'?'type="number" step="1"':''} value="${esc(value)}" placeholder="请输入${esc(label)}">`
  const dialog=document.createElement('dialog')
  dialog.className='fl-value-editor'
  dialog.setAttribute('aria-label','设置'+label)
  dialog.innerHTML=`<form class="stack"><h3>设置${esc(label)}</h3>
    <div class="stack"><small class="muted">${type==='数组'?'每行填写一项':esc(type)}</small>${control}</div>
    <small role="alert" hidden></small>
    <div class="row spread"><button type="button" class="btn ghost" data-clear>允许省略</button>
    <div class="row"><button type="button" class="btn" data-cancel>取消</button><button class="btn primary">应用</button></div></div></form>`
  const finish=next=>{dialog.close();apply(next)}
  dialog.querySelector('[data-cancel]').onclick=()=>dialog.close()
  dialog.querySelector('[data-clear]').onclick=()=>finish(null)
  for(const btn of dialog.querySelectorAll('.choice button'))btn.onclick=()=>{
    for(const key of btn.parentElement.children)key.setAttribute('aria-pressed',key===btn)
  }
  dialog.querySelector('form').onsubmit=e=>{
    e.preventDefault()
    const next=options ? dialog.querySelector('[aria-pressed=true]')?.textContent : dialog.querySelector('input,textarea').value
    if(!next?.trim()){
      const error=dialog.querySelector('[role=alert]')
      error.textContent=options?'请选择一项':'请填写默认值，或选择允许省略'
      error.hidden=false
      return
    }
    finish(next)
  }
  dialog.onkeydown=e=>e.stopPropagation()
  dialog.onclose=()=>dialog.remove()
  $('#app').append(dialog)
  dialog.showModal()
}

function flowSampleInput(s,pin) {
  const value=s.flExampleValues?.[pin.label]
  return flowInputButton(pin,value===undefined&&pin.label==='提示语'?'请选择导出范围':value,
    `data-go="" data-fl-sample="${esc(pin.label)}"`)
}
document.addEventListener('click',e=>{
  const btn=e.target.closest('[data-fl-sample]')
  if(!btn)return
  const label=btn.dataset.flSample
  flowEditValue({label,type:flowPortType(label)},btn.classList.contains('empty')?null:btn.textContent,value=>{
    state.flExampleValues={...state.flExampleValues,[label]:value}
    paint()
  })
})

function flowNodeCard(v,n,layout,renderPin,attrs='',renderInput) {
  const {width,head,height,sides}=layout
  const [input,output]=sides
  const r={a:10,b:3,c:3,d:14,e:18}[v]
  const color=n.tone
  const titleX=v==='c'?14:43
  const menu=output.exec.length>1
  const line=width-(menu?22+Math.max(...output.exec.map(pin=>pin.label.length))*14:0)
  const textWidth=line-titleX-9
  const abbreviated=(value,size)=>{
    const count=Math.floor(textWidth/size)
    return value.length>count ? value.slice(0,count-1)+'…' : value
  }
  const port=(pin,multiple)=>{
    const {x,y,label,right,type}=pin
    const exec=type==='执行'
    const socket=exec ? '<path class="fl-socket" d="M-5 -6H0L6 0L0 6H-5Z"/>' : type==='数组' ?
      '<rect class="fl-socket" x="-5" y="-5" width="10" height="10" rx="1.6"/>' : '<circle class="fl-socket" r="5"/>'
    const caption=exec&&!multiple ? '' : `<text x="${right?-14:14}" y="4.5" text-anchor="${right?'end':'start'}">${esc(label)}</text>`
    const tone=['失败','执行失败','错误信息','错误输出'].includes(label)?'fail':
      ['取消','未通过','假','拒绝'].includes(label)?'cancel':exec&&right&&multiple?'success':''
    return `<g class="fl-port ${exec?'exec':'data'} ${tone} ${right?'out':'in'}" transform="translate(${x} ${y})" data-label="${esc(label)}" ${renderPin(pin)}>
      <title>${esc(label+' / '+type)}</title>${socket}${caption}<circle class="fl-port-hit" r="11"/></g>`
  }
  const branches=side=>side.exec.map(p=>port(p,side.exec.length>1)).join('')
  const values=input.data.map((p,i)=>{
    const left=22+p.label.length*14
    const right=output.data[i]?22+output.data[i].label.length*14:14
    return `<foreignObject x="${left}" y="${p.y-12}" width="${width-left-right}" height="24">${renderInput(p)}</foreignObject>`
  }).join('')
  const title=n.title
  const subtitle=n.subtitle
  const symbol=v==='c' ? '' : `<g class="fl-symbol" transform="translate(11 ${head/2-13})">
    <rect width="26" height="26" rx="${v==='b'?3:v==='e'?13:8}"/>
    <g transform="translate(4 4)">${icon(n.glyph,18)}</g></g>`
  return `<g class="fl-node fl-${color}${n.focused?' focused':''}" role="button" tabindex="0" aria-label="${esc(title)}" ${attrs}>
    <title>${esc(title+' / '+subtitle)}</title>
    ${n.focused?`<rect x="-5" y="-5" width="${width+10}" height="${height+10}" rx="${r+5}" class="fl-halo"/>`:''}
    <rect width="${width}" height="${height}" rx="${r}" class="fl-face"/>
    <g class="fl-heading">
      <rect x="1" y="1" width="${width-2}" height="${head-2}" rx="${r}" class="fl-cap"/>
      ${height>head?`<path class="fl-cap" d="M1 ${head-r-1}h${width-2}v${r+1}H1Z"/><path class="fl-rule" d="M1 ${head}H${width-1}"/>`:''}
      ${symbol}
      <text x="${titleX}" y="${head/2-3}" class="fl-node-name">${esc(abbreviated(title,15))}</text>
      <text x="${titleX}" y="${head/2+16}" class="fl-node-sub">${esc(abbreviated(subtitle,12))}</text>
      ${menu?`<path class="fl-separator" d="M${line} 7V${head-7}"/>`:''}
      <g class="fl-branches fl-inlets">${branches(input)}</g>
      <g class="fl-branches fl-outlets">${branches(output)}</g>
    </g>
    <g class="fl-data-ports">${sides.map(side=>side.data.map(p=>port(p,false)).join('')).join('')}${values}</g>
  </g>`
}

// 画布、连线表单、节点配置和控件对照共用同一个动作实例。
function flowNodeSample(v,s,destinations,renderInput) {
  const n={title:'选择导出范围',subtitle:'请求选择',glyph:'session',tone:'gold',width:242,
    inputs:['执行','提示语','候选项'],outputs:['成功','取消','失败','所选内容','错误信息']}
  const layout=flowNodeLayout(n)
  const targets=destinations || ['生成预览','取消导出','展示错误']
  const selected=Number(s.flOutlet||0)
  const goBranch=i=>`data-go="@flOutlet=${i}"`
  const links=layout.sides[1].exec.map(({label,y},i)=>{
    const ty=[23,77,131][i]
    return `<g class="fl-example-link ${!targets[i]?'cut':''} ${['success','cancel','fail'][i]} ${i===selected?'on':''}" ${goBranch(i)} role="button" tabindex="0" aria-pressed="${i===selected}" aria-label="${label}，${esc(targets[i]||'未连接')}">
      <path d="M256 ${y+12}C280 ${y+12} 281 ${ty} 307 ${ty}"/>
      <rect x="307" y="${ty-16}" width="84" height="32" rx="${v==='b'?2:8}"/>
      <text x="349" y="${ty+5}" text-anchor="middle">${esc((targets[i]||'未连接').length>5?targets[i].slice(0,4)+'…':targets[i]||'未连接')}</text>
    </g>`
  }).join('')
  const card=flowNodeCard(v,n,layout,p=>p.right&&p.type==='执行'?goBranch(p.index):'data-go="wiring"','transform="translate(14 12)" data-go="nodeConfig"',renderInput || (pin=>flowSampleInput(s,pin)))
  return `<div class="fl-root fl-example">
    <svg viewBox="0 0 403 ${layout.height+24}" aria-label="选择导出范围的三个执行出口">${links}${card}</svg>
    <div class="fl-example-track">${icon('workflow',16)}<b>${n.outputs[selected]}</b>${icon('arrow',15)}${esc(targets[selected]||'未连接')}</div>
  </div>`
}

function flowPage(id, v, s) {
  const example=key=>elementPage(elements['x-'+key],v,s)
  const B = v === 'b', C = v === 'c', D = v === 'd', E = v === 'e'
  const input = (name, value = '', attr = '') => `<input name="fl${esc(name)}" value="${esc(value)}" ${attr}>`
  const val = (name, fallback) => s.inputs?.['fl' + name] ?? fallback
  const check = (name, label, on = false) => `<label class="fl-check"><input type="checkbox" name="fl${esc(name)}" ${on ? 'checked' : ''}>${esc(label)}</label>`
  const row = (html, cls = '') => `<div class="row fl-row ${cls}">${html}</div>`
  const stack = html => `<div class="stack fl-stack">${html}</div>`
  const muted = text => `<p class="small muted">${esc(text)}</p>`
  const note = (html, tone = '') => `<aside class="fl-note ${tone}">${html}</aside>`
  const more = (label, html, open = false) => `<details class="fl-more" ${open ? 'open' : ''}><summary>${esc(label)}</summary>${html}</details>`
  const num = n => String(n + 1).padStart(2, '0')
  const mini = (text, target, glyph = '') => btn(text, target, glyph, 'mini')
  const primary = (text, target, glyph = '') => btn(text, target, glyph, 'primary')
  const pick = (key, options, current = options[0]) => choice('fl' + key, options, current)
  const page = html => `<div class="fl-root">${html}</div>`
  const callbacks = []
  const command = fn => `data-fl="${callbacks.push(fn) - 1}"`
  const act = (label, fn, glyph = '', cls = 'mini') => `<button class="btn ${cls}" ${command(fn)}>${glyph ? icon(glyph, 16) : ''}${esc(label)}</button>`
  const glyph = (name, label, fn, pressed = false) => `<button class="fl-tool" title="${label}" aria-label="${label}" aria-pressed="${pressed}" ${command(fn)}>${icon(name, 16)}</button>`
  const show = (data, target, message) => {
    Object.assign(s, data)
    if (target) go(target)
    else paint()
    if (message) notice(message)
  }
  const stats = items => `<dl class="fl-facts">${items.map(([k, x]) => `<dt>${k}</dt><dd>${esc(x)}</dd>`).join('')}</dl>`
  const search = label => `<label class="fl-search">${icon('search', 16)}<input type="search" placeholder="${label}" aria-label="${label}" data-fl-filter></label>`
  const flEvent = (type, handler, options) => {
    const key = 'flOn' + type
    if (document[key]) document.removeEventListener(type, document[key], options)
    document[key] = handler
    document.addEventListener(type, handler, options)
  }
  flEvent('click', e => {
    const el = e.target.closest('[data-fl]')
    if (el) callbacks[el.dataset.fl](e)
  })
  flEvent('input', e => {
    if (!e.target.matches('[data-fl-filter]')) return
    const root = e.target.closest('.fl-root')
    const q = e.target.value.trim().toLowerCase()
    let count = 0
    for (const el of root.querySelectorAll('[data-fl-item]')) {
      el.hidden = !(el.textContent + el.dataset.flItem).toLowerCase().includes(q)
      if (!el.hidden) count++
    }
    for (const el of root.querySelectorAll('[data-fl-category]')) {
      el.hidden = !el.querySelector('[data-fl-item]:not([hidden])')
      el.open = q ? !el.hidden : el.hasAttribute('data-start-open')
    }
    root.querySelector('.fl-empty').hidden = count > 0
  })
  const empty = '<p hidden class="fl-empty">没有匹配项，请换一个关键词。</p>'
  const catalog = [['blueprints', '蓝图'], ['operations', '操作'], ['types', '类型']]
  const projectRun = {docs:831,components:830,store:842}[s.projectKind||'store']
  const store = projectRun===842
  const bp = [
    [s.flName0 || '导出确认', '任务操作', '分析导出范围', '请求选择', 3, store?842:null],
    [s.flName1 || '默认开发', '任务添加', '功能开发', '更新状态', 6, store?841:projectRun],
    [s.flName2 || '项目盘点', '项目操作', '分析需求', '选择建议', 2, store?840:null],
  ]
  if (s.flName3) bp.push([s.flName3, s.flTemplate ? '任务添加' : '待设置', s.flTemplate ? '开发与测试' : '添加节点', s.flTemplate ? '独立审查' : '检查并保存', 1])
  const enabled = i => s['flEnabled' + i] ?? (i !== 3)
  const toggle = i => act(enabled(i) ? '停用' : '启用', () => show({['flEnabled' + i]: !enabled(i)}, '', enabled(i) ? '已停止接收新事件，已有执行会继续运行' : '蓝图已启用'), enabled(i) ? 'pause' : 'play')
  const editBP = i => show({flBP: i, flNode: i===0?2:1,flZoom:100,flPan:[0,0], flEdge: null, flMulti:false, flUndo:[], flRedo:[], flView:null, flConfig:null, flPort:null}, 'blueprint')
  const openRun = i => show({runId: bp[i][5], flStep: null, flEdge:null}, 'run')
  const defaultOperations = [
    ['项目盘点', '项目', '需求文档', '盘点代理', 1],
    ['导出确认', '任务', '导出格式', '参考任务', 1],
    ['代码审查', '任务', '检查要求', '运行测试', 0],
  ]
  const opList = s.flOperations || defaultOperations
  const typeList = s.flTypes || [
    ['任务建议', '结构体', '标题、内容、优先级、相关文件'],
    ['优先级', '枚举', '低 = low，普通 = normal，高 = high'],
    ['任务', '结构体', '标识、标题、内容、状态、归档时间'],
    ['代理', '结构体', '模型、指令、MCP 服务、技能'],
    ['任务状态', '枚举', '未完成、进行中、已完成'],
    ['事件来源', '枚举', '用户操作、蓝图操作'],
  ]
  const path = labels => `<div class="fl-path">${labels.map((t, i) => `<strong class="fl-hop">${i ? icon('arrow', 15) : ''}<span>${esc(t)}</span></strong>`).join('')}</div>`
  const customType = i => i<2 || i>=6
  const opIndex = s.flOp ?? 0
  const op = opList[opIndex]
  const type = typeList[s.flType ?? 0]
  const operationEdit = i => show({flOp: i, flNewOp: false}, 'operationEdit')
  const typeEdit = i => show({flType: i, flNewType: false}, 'typeEdit')

  if (catalog.some(([k]) => k === id)) {
    const blue = id === 'blueprints', ops = id === 'operations'
    const label = blue ? '蓝图' : ops ? '操作' : '类型'
    const list = blue ? bp : ops ? opList : typeList
    const sel = +s['flPick' + id] || 0
    const create = () => blue ? show({flRename: null}, 'newBlueprint') : ops ? show({flNewOp: true}, 'operationEdit') : show({flNewType: true}, 'typeEdit')
    const head = title(label + '目录', (blue ? btn('开发验收模板', 'verification', 'check') : '') + act('新建' + label, create, 'plus', 'primary'))
    const actions = i => {
      if (blue) return act('编辑', () => editBP(i), 'edit') + toggle(i) + act('改名', () => show({flRename: i}, 'newBlueprint')) + (bp[i][5] ? act(bp[i][5]===830?'查看失败':s['flStop'+bp[i][5]]?'已停止':'执行中', () => openRun(i), 'activity') : '') + act('记录', () => show({tkGraph:bp[i][0],tkPagehistory:0},'history'), 'history')
      if (ops) return (opList[i][1] === '项目' ? mini('执行', 'projectTrigger', 'play') : '') + act('编辑', () => operationEdit(i), 'edit') + act('复制', () => show({flOp: i}, 'operationCopy'), 'copy') + (i === 0 ? act('恢复内置', () => show({flReset: true}), 'refresh') : '') + (opList[i][4] ? act('触发记录', () => show({tkOperation:opList[i][0],tkPageevents:0},'events')) : mini('关联蓝图', 'blueprints'))
      return customType(i) ? act('编辑', () => typeEdit(i), 'edit') : badge('内置只读')
    }
    const badgeFor = i => blue ? badge(enabled(i) ? '已启用' : '已停用', enabled(i) ? 'ok' : '') : badge(list[i][1], 'info')
    const sub = i => blue ? 'v' + list[i][4] + (i === 0 && store ? ' 生效，v' + (s.flSaved0 || 4) + ' 空闲后生效' : i === 3 ? ' 已保存' : s['flSaved'+i] ? ' 生效，v'+s['flSaved'+i]+' 空闲后生效' : ' 生效中') : ops ? (list[i][5]?.length ?? 2)+' 个参数，' + (list[i][4] ? '1 个有效入口' : '暂无有效入口') + (i===0?'，内置':'') + ((list[i][6] ?? i===1)?'，已固定':'') : list[i][2]
    const tags = i => blue ? path(list[i].slice(1,4)) : ops ? path([list[i][1] + '操作', list[i][0], list[i][4] ? '蓝图入口' : '等待接入']) : path([list[i][1], list[i][0], customType(i) ? '项目类型' : '内置'])
    const glyphName = i => blue ? 'workflow' : ops ? i ? 'file' : 'folder' : list[i][1] === '枚举' ? 'list' : 'cube'
    const summary = i => stack(`<h2>${esc(list[i][0])}</h2>` + row(badgeFor(i)) + tags(i) + muted(sub(i)) + (ops ? stats([['参数一', list[i][2]], ['参数二', list[i][3]]]) : '') + row(actions(i)))
    const split = B || E
    const entries = list.map(([name], i) => `
      <article class="fl-entry ${sel === i && split ? 'is-on' : ''}" data-fl-item="${esc(sub(i))}">
        <button class="fl-label" ${command(() => split ? show({['flPick' + id]: i}) : blue ? editBP(i) : ops ? operationEdit(i) : customType(i) ? typeEdit(i) : show({flBuiltin: s.flBuiltin === i ? null : i}))}>
          ${C ? `<em>${num(i)}</em>` : `<span class="fl-tile">${icon(glyphName(i), B ? 15 : 20)}</span>`}
          <span><span class="row fl-row"><b>${esc(name)}</b>${badgeFor(i)}</span>${muted(sub(i))}</span>
        </button>
        ${D ? tags(i) : ''}${split ? icon('right', 16) : row(actions(i))}
        ${!split && !blue && !ops && s.flBuiltin === i ? note('可用于操作参数、变量与请求表单。' + list[i][2]) : ''}
      </article>`).join('')
    const intro = blue ? '停用后不再接收新事件，已开始的执行会继续。' : ops ? '同名操作可以作为事件入口，修改定义不会触发执行。' : '自定义类型可用于操作参数、变量、请求表单和代理输出。'
    const reset = ops && s.flReset ? note(stack('恢复「项目盘点」的内置名称和参数？固定位置与原有蓝图都会保留。' + row(act('取消', () => show({flReset: false})) + act('确认恢复', () => show({flReset: false,flOperations:[['项目盘点','项目','需求文档','盘点代理',1,null,opList[0][6]],...opList.slice(1)]}, '', '已恢复内置定义'), 'refresh', 'primary'))), 'warn') : ''
    return page(head + stack(row(tabs(catalog, id) + search('搜索' + label), 'spread') + reset +
      `<div class="fl-directory">${stack(entries + empty)}${split ? `<article class="panel">${summary(sel)}</article>` : ''}</div>` + muted(intro)))
  }

  // 同一组表单内容在工作台、控制台、横向清单、项目页签和双栏分步浏览间切换。
  function form(name, back, sections, action, side = '', intro = '') {
    const key = 'flSection' + id
    const active = Math.min(+s[key] || 0, sections.length - 1)
    const select = i => {
      show({[key]: i})
      document.querySelector('.fl-form')?.scrollIntoView({block: 'nearest'})
    }
    const steps = sections.map(([label], i) => `<button class="fl-step ${i === active ? 'is-on' : ''}" ${command(() => select(i))}><em>${num(i)}</em>${esc(label)}</button>`).join('')
    const controls = row((E && active ? act('上一步', () => select(active - 1), 'left') : btn('返回', back, 'left')) + (E && active + 1 < sections.length ? act('下一步', () => select(active + 1), 'arrow', 'primary') : action), 'spread')
    const body = sections.map(([label, html], i) => (B || D || E) && i !== active ? '' :
      `<section class="fl-section stack"><h3>${B || D || E ? '' : `<em>${num(i)}</em>`}${esc(label)}</h3>${html}</section>`).join('')
    return page(title(name, mini(back === 'blueprint' ? '返回画布' : back === 'run' ? '返回执行' : '返回', back, 'left'), intro) +
      `<div class="fl-form">
        ${B || D || E ? `<nav class="fl-steps">${steps}</nav>` : ''}
        <div class="stack fl-sheet">${body}${controls}</div>
        ${side ? `<aside class="fl-summary stack">${side}</aside>` : ''}
      </div>`)
  }
  const dataTypes = ['文本','整数','小数','逻辑','任务','代理','会话',...typeList.filter((_,i) => customType(i)).map(t=>t[0]),'任务状态']
  const dataType = (key, current, session = true, array = false) => more(s['fl' + key] || current, pick(key, session ? dataTypes : dataTypes.filter(x => x !== '会话'), current) + check(key + 'Array','使用数组',array))
  const chooseCommand = field('测试命令', pick('Command', ['单元测试','前端检查']) + note(`<code>${s.flCommand === '前端检查' ? 'npm run check' : 'go test ./...'}</code>`) + mini('管理项目命令', 'projectSettings', 'settings'))
  const newBlueprint = id === 'newBlueprint'
  const applying = act('应用到画布', () => show({flDirty:true}, 'blueprint', '已应用，保存后生效'), 'check', 'primary')
  if (newBlueprint || id === 'verification') {
    const rename = newBlueprint && s.flRename != null
    const key = rename ? 'Rename' + s.flRename : newBlueprint ? 'New' : 'Verify'
    const defaultName = rename ? bp[s.flRename][0] : newBlueprint ? '' : '开发与自动验收'
    const sections = [['蓝图名称', input(key, defaultName, 'aria-label="蓝图名称" placeholder="例如，需求评审"') + muted(rename ? '现有版本和执行记录保留。' : '新蓝图默认停用。完成连线并保存后即可启用。')]]
    if (!newBlueprint) sections.push(['测试与独立审查', chooseCommand + field('审查代理', pick('Reviewer', ['跟随项目','代码审查','功能开发']), '每次审查都开启新会话。')], ['未通过时', field('最多修复次数', input('Repairs', '2', 'type="number" min="0" step="1"'), '开发会话会修复后重新验收。填 0 则直接退回未完成。')])
    return form(rename ? '重命名蓝图' : newBlueprint ? '新建蓝图' : '开发验收模板', 'blueprints', sections,
      act(rename ? '保存名称' : '创建并查看', () => {
        const name = val(key, defaultName).trim()
        if (!name) return notice('请先填写蓝图名称')
        if (rename) show({['flName' + s.flRename]: name, flRename: null}, 'blueprints')
        else show({flName3:name, flBP:3, flTemplate:!newBlueprint, flNode:newBlueprint?0:1, flEnabled3:false, flGraph3:null, flUndo:[], flRedo:[], flView:null, flConfig:null,flPort:null}, 'blueprint')
      }, rename ? 'check' : 'plus', 'primary'),
      rename ? stats([['原名称', defaultName], ['项目', s.project]]) : newBlueprint ? '<h3>创建后</h3>' + path(['添加事件','连接动作','检查启用']) + mini('使用开发验收模板', 'verification') : '<h3>用户添加未完成任务时</h3>' + path(['开发','测试','审查','完成']) + note('启用前请先停用「默认开发」，避免同一需求开发两次。','warn'))
  }
  function fields(key, initial, rules = true, session = true) {
    const items = s[key] || initial
    return stack(items.map(([name, t, def], i) => {
      const k = key + i
      const type = s['fl' + k] || t
      const rule = def == null ? '允许省略' : '默认值'
      const fallback = type === '代理' ? pick(k+'Agent',['跟随项目','功能开发','代码审查']) : type === '逻辑' ? pick(k+'Bool',['是','否']) : type === '任务' ? pick(k+'Task',['#128 订单导出','#127 优惠券']) : input(k+'Default', def || '', 'aria-label="默认值"')
      return `<div class="fl-fieldline">
        <div class="fl-fieldhead">${input(k+'Name',name, 'aria-label="字段名称" placeholder="名称"')}${dataType(k,t,session,['相关文件','候选项'].includes(name))}${glyph('close','移除字段', () => show({[key]:items.filter((_,j) => i !== j)}))}</div>
        ${rules && type !== '会话' ? row(pick(k+'Rule',['允许省略','默认值'],rule) + ((s['fl'+k+'Rule'] || rule) === '默认值' ? fallback : '')) : input(k+'Description', def || '', 'placeholder="说明" aria-label="字段说明"')}
      </div>`
    }).join('') + row(act('添加字段', () => show({[key]:[...items,['','文本']]}), 'plus') + mini('类型目录','types','cube')))
  }
  if (id === 'operationEdit') {
    const fresh = s.flNewOp
    const name = fresh ? '新建操作' : op[0]
    const saveOperation = () => {
      const changed = val('Op'+name,fresh?'':name).trim()
      if (!changed) return notice('请填写操作名称')
      const data = opList.slice()
      const i = fresh ? opList.length : opIndex
      const items = (s['flParams'+name]||params).map(([label,t,def],j) => {
        const k='flParams'+name+j
        return [val(k+'Name',label),s['fl'+k]||t,val(k+'Default',def)]
      })
      data[i] = [changed, fresh ? s.flTarget || '项目' : op[1],items[0]?.[0] || '无',items[1]?.[0] || '无',fresh ? 0 : op[4],items,val('Pin'+name,!fresh && opIndex===1)]
      show({flOperations:data,flPickoperations:i,flOp:i,flNewOp:false},'operations','操作已保存，可在蓝图中添加同名事件')
    }
    const params = fresh ? [] : op[5] || [[['需求文档','文本','docs/prd.md'],['盘点代理','代理','跟随项目']],[['导出格式','文本','CSV'],['参考任务','任务','#128']],[['检查要求','文本'],['运行测试','逻辑','是']]][opIndex]
    return form(fresh ? name : '编辑操作', 'operations', [
      ['基本信息', field('操作名称', input('Op'+name, fresh ? '' : name)) + field('使用位置', fresh ? pick('Target',['项目','任务']) : badge(op[1] + '操作'), fresh ? '' : '创建后使用位置固定。') + check('Pin'+name,'固定到项目工具栏或任务卡片',!fresh && opIndex === 1)],
      ['操作参数',fields('flParams'+name, params)]],
      act('保存操作',saveOperation,'save','primary'), '<h3>同名事件入口</h3>' + path([name,'触发事件','执行蓝图']) + note('改名会保留原有连线。更换参数类型后，请重新连接并保存蓝图。') + mini('查看蓝图','blueprints'))
  }
  if (id === 'operationCopy') {
    const dest = s.flDestination || s.projects.find(x=>x!==s.project) || s.project
    return form('复制「' + op[0] + '」', 'operations', [
      ['目标项目', pick('Destination',s.projects,dest)],
      ['关联数据', opIndex === 1 ? field('重新选择参考任务', pick('Reference'+dest, {'文档站':['更新安装说明','补齐接口示例'],'组件库':['规范输入框错误状态','补齐复选框状态'],'云舟商城':['订单列表支持导出 CSV','补齐优惠券过期校验']}[dest] || ['尚无可选任务'])) : stats([['参数一',op[2]],['参数二',op[3]]])]],
      act('复制到' + dest, () => {
        const target=workspaces.get(dest)
        const entries=[...(target.flOperations || defaultOperations)]
        entries.push([op[0]+' 副本',op[1],op[2],op[3],0,op[5] || [[op[2],'文本'],[op[3],'文本']],false])
        Object.assign(target,{flOperations:entries,flPickoperations:entries.length-1})
        switchProject(dest,'operations')
        notice('已将操作和关联类型复制到'+dest)
      },'copy','primary'), path([s.project,dest]) + note('复制后请在目标项目的蓝图中接入新事件。'))
  }
  if (id === 'typeEdit') {
    const fresh = s.flNewType
    const kind = fresh ? (s.flKind || '结构体') : type[1]
    const members = s.flMembers || type[3]?.members || [['低','low'],['普通','normal'],['高','high']]
    const struct = kind === '结构体'
    const fieldsKey = 'flStruct'+(fresh?'New':'')
    const initial = fresh ? [] : type[3]?.fields || [['标题','文本','建议名称'],['内容','文本','建议细节'],['优先级','优先级','建议排序'],['相关文件','文本','项目相对路径']]
    const saveType = () => {
      const changed = val('Type'+(fresh?'New':type[0]),fresh?'':type[0]).trim()
      if (!changed) return notice('请填写类型名称')
      const data = typeList.slice()
      const rows = struct ? (s[fieldsKey]||initial).map(([label,t,desc],i)=>[val(fieldsKey+i+'Name',label),s['fl'+fieldsKey+i]||t,val(fieldsKey+i+'Description',desc)]) : members.map(([label,value],i)=>[val('EnumName'+i,label),val('EnumVal'+i,value)])
      const text = rows.map(([n,t]) => struct ? n : n+' = '+t).join('、')
      const fork = fresh || text!==type[2].replaceAll('，','、') || (struct && rows.some(([,t],i)=>t!==initial[i]?.[1]))
      const i = fork ? data.length : s.flType ?? 0
      data[i] = [changed,kind,text,struct ? {fields:rows} : {members:rows}]
      show({flTypes:data,flPicktypes:i,flType:i,flNewType:false},'types',!fresh && fork ? '已创建新类型，原类型和连线保留' : '类型已保存')
    }
    const enumRows = field('成员值类型',pick('Enum',['文本','整数','小数','逻辑'])) + members.map(([name, value], i) =>
      `<div class="fl-fieldhead">${input('EnumName'+i, name, 'placeholder="名称" aria-label="成员名称"')}${s.flEnum === '逻辑' ? pick('EnumVal'+i,['是','否']) : input('EnumVal'+i, !s.flEnum || s.flEnum === '文本' ? value : String(i), 'placeholder="成员值" aria-label="成员值"')}${glyph('close','移除成员', () => show({flMembers: members.filter((_,j) => j !== i)}))}</div>`).join('') + act('添加成员', () => show({flMembers: [...members,['','']]}),'plus')
    return form(fresh ? '新建类型' : '编辑类型','types', [
      ['类型定义',field('类型名称',input('Type'+(fresh?'New':type[0]),fresh ? '' : type[0])) + (fresh ? pick('Kind',['结构体','枚举']) : badge(kind))],
      [struct ? '结构体字段' : '枚举成员',struct ? fields(fieldsKey,initial,false) : enumRows]],
      act('保存类型',saveType,'save','primary'), '<h3>可用位置</h3>' + row(mini('操作参数','operationEdit') + mini('蓝图变量','variables') + mini('代理输出','nodeConfig')) + (!fresh ? note('更换字段类型、增减字段或修改枚举值会创建新类型。原有类型和连线保留。') : ''))
  }

  const isRun = ['run','runStep','runLogs','runFailure'].includes(id)
  const rid = id === 'runFailure' ? projectRun===830||+s.runId===830?830:+s.runId===836?836:839 : +s.runId || projectRun || 842
  const triggered = s.tkRuns?.find(r => r.num === rid)
  const eventId = ({841:839,834:835})[rid] || rid
  const eventLink = (label = '触发事件') => act(label,() => show({tkEvent:eventId},'event'),'bolt')
  const failure = [830,836,839].includes(rid)
  const stopped = rid === 837 || s['flStop'+rid]
  const done = [834,835,838].includes(rid)
  const bi = isRun ? [836,840].includes(rid) || triggered?.graph === '项目盘点' ? 2 : [835,842].includes(rid) || triggered?.graph === '导出确认' ? 0 : 1 : s.flBP ?? (projectRun===831||projectRun===830?1:0)
  const [bpName,,,,version] = bp[bi]
  const taskId = triggered?.task || ({830:59,831:82,838:126,842:128,837:128,834:128,835:128,833:125})[rid] || 127
  const task = bi === 2 ? '' : '#'+taskId+' '+(s.tasks.find(t => t.id===taskId)?.title || '已删除')
  const waiting = !stopped && !done && !failure && (rid === 842 || rid === 840) && !s.tkAnswers?.[rid === 840 ? 'answerMany' : 'answer']
  const status = stopped ? '已停止' : done ? '已完成' : failure ? '执行失败' : waiting ? '待选择' : rid===833 ? '等待执行' : '执行中'
  const current = triggered ? triggered.no-1 : rid === 836 ? 1 : [830,831,839,841,837,833].includes(rid) ? 2 : rid === 840 || done ? 4 : 3
  const names = [
    ['导出确认','读取任务','分析导出范围','选择导出范围','生成预览'],
    ['任务添加','检查任务状态','功能开发','检查完成情况','更新任务状态'],
    ['项目盘点','读取需求文档','生成任务建议','整理建议','选择任务建议'],
    ['任务添加','验证状态','开发与测试','独立审查','退回修改'],
  ][bi]
  if (bi===1 && (projectRun===831 || rid===831)) names[2]='整理文档'
  const testCommand = bi===1 && (projectRun===830 || rid===830)
  if (testCommand) names[2]='测试组件'
  const steps = names.slice(0, current + 1)
  const reason = rid===830 ? '测试命令返回退出码 1' : rid === 836 ? '找不到 docs/spec.md' : '调用超时，已达到 30 分钟上限'
  const statusTone = failure ? 'bad' : waiting ? 'warn' : stopped ? '' : done ? 'ok' : 'info'
  const runLink = (label, num, target = 'run') => act(label, () => show({runId:num, flStep:null, flEdge:null}, target), 'activity')
  const kinds = [
    ['事件入口', 'bolt', '任务添加 任务编辑 任务状态变化 任务归档 任务恢复 任务删除 导出确认 项目盘点 代码审查'],
    ['代理和工具','robot','调用代理 继续会话 获取会话代理 调用MCP工具 获取项目默认代理 读取代理配置'],
    ['交互和调试','session','展示信息 展示差异 请求确认 请求输入 请求选择 自定义按钮 输出调试信息 断点 主动报错'],
    ['任务管理','file','创建任务 编辑任务 归档任务 恢复任务 删除任务 追加任务记录 获取任务会话 设置任务会话 移除任务会话'],
    ['控制流程','branch','判断 多路分支 并发 汇合 遍历数组 次数循环 条件循环 跳出循环 继续循环 延时 等待条件 执行一次 开关 主动结束'],
    ['项目和文件','folder','获取项目名称 获取项目路径 获取项目说明 获取任务看板 获取项目任务统计 读取任务 获取任务执行记录 获取任务成果 获取当前执行信息 读取文件 获取项目文件列表 文件是否存在 搜索项目文件'],
    ['开发工具','terminal','写入文件 追加文件 获取Git状态 获取Git差异 获取提交记录 执行项目命令'],
    ['触发操作','play','触发项目盘点 触发导出确认 触发代码审查'],
    ['变量','cube','读取导出设置 设置导出设置 读取修复次数 设置修复次数 读取开发会话 设置开发会话'],
    ['常量','braces','文本常量 逻辑常量 整数常量 小数常量 任务常量 代理常量 任务建议常量 优先级常量 文本数组常量 任务数组常量'],
    ['比较和选择','review','比较 相等 并且 或者 取反 是否提供 条件选择 是否为空 范围判断 多路选择 取首个有效值 转换类型'],
    ['文本','edit','格式化文本 拼接文本 拆分文本 合并文本数组 包含文本 替换文本 截取文本 文本长度 去除首尾空白 正则匹配'],
    ['数组','list','构造数组 追加元素 合并数组 移除元素 数组包含 查找元素 筛选数组 数组去重 数组排序 数组切片 提取属性 数组差集 数组交集 数组计数 取数组项'],
    ['数学和时间','clock','算术运算 随机数 当前时间 格式化时间 时间加减 时间差'],
    ['读取属性','layers','任务标题 任务内容 任务状态 代理模型 代理指令 任务建议优先级'],
    ['构造结构体','blocks','构造代理 构造任务建议 构造导出设置'],
  ]
  const blank = bi === 3 && !s.flTemplate
  const graphKey = 'flGraph'+bi
  const blankGraph = {positions:{},removed:[],cut:[],extra:[],links:[]}
  const graph = !isRun && id !== 'versions' && s[graphKey] || blankGraph
  const extra = graph.extra
  const base = blank ? 0 : 7
  const addNode = (name, group) => show({[graphKey]:{...graph,extra:[...extra,[name,group]]},flUndo:[...s.flUndo||[],graph],flRedo:[],flDirty:true,flConfig:null,flNode:base + extra.length,flEdge:null,flInspector:true}, 'blueprint','已添加「' + name + '」')
  if (id === 'palette') {
    const library = kinds.map(([label, symbol, names], i) => {
      const open = B ? i < 5 : E ? i === 1 : i < 3
      const items = names.split(' ')
      return `<details class="fl-category" data-fl-category ${open ? 'open data-start-open' : ''}>
        <summary>${icon(symbol, 17)}${label}<span class="muted">${items.length}</span></summary>
        <div class="fl-items">${items.map(name => `<button data-fl-item="${label}${name === '调用代理' ? ' Agent' : ''}" ${command(() => addNode(name,i))}>${icon('plus',14)}${name}</button>`).join('')}</div>
      </details>`
    }).join('')
    const short = row(mini('操作','operations','bolt') + mini('类型','types','cube') + mini('变量','variables','layers'))
    const quick = stack('<h3>常用节点</h3>' + [['调用代理',1],['请求选择',2],['判断',4],['执行项目命令',6]].map(([name,i]) => act(name, () => addNode(name,i), kinds[i][1])).join('') + '<h3>项目定义</h3>' + short + muted('选择节点即可添加到「' + bpName + '」。'))
    return page(title('添加节点', btn('返回画布','blueprint','left'), bpName) +
      `<div class="fl-palette"><section class="stack">${search(B ? '搜索节点或分组  /' : '搜索节点或分组')}${empty}<div class="fl-library">${library}</div></section><aside class="panel">${quick}</aside></div>`)
  }
  const defaultVars = [['导出设置','导出配置','蓝图共享','CSV，含列名'],['修复次数','整数','本次执行','0'],['开发会话','会话','当前分支','空']]
  const vars = s.flVars || defaultVars
  if (id === 'variables') {
    const vi = +(s.flVar || 0)
    const item = vars[vi]
    const [name, kind, scope, init] = item || ['','文本','蓝图共享','']
    const key = 'Var'+vi
    const typ = item ? kind : s.flVarType || kind
    const range = s['flScope'+vi] || scope
    const list = vars.map(([n,t,r,x], i) => `<button class="fl-var ${i === vi ? 'is-on' : ''}" data-go="@flVar=${i}"><b>${esc(n)}</b>${badge(r)}${muted(t+' / '+x)}</button>`).join('')
    const definition = field('变量名称', input(key, name)) + field('变量类型', item ? badge(typ) : dataType('VarType','文本')) + field('作用范围', pick('Scope'+vi,['蓝图共享','本次执行','当前分支'],scope), {'蓝图共享':'所有执行都能读取和更新当前值。','本次执行':'每次开始执行时重新初始化。','当前分支':'并发时复制当前值，汇合后使用初始值。'}[range]) + (typ === '会话' ? note('初始值为空。运行时连接会话输出即可赋值。') : field('初始值',input(key+'Init',init)))
    const update = () => {
      const data = vars.slice()
      if (!val(key,name).trim()) return notice('请填写变量名称')
      data[vi] = [val(key,name),typ,range,val(key+'Init',init)]
      show({flVars:data,flDirty:true},'blueprint','变量已应用到画布')
    }
    return form('蓝图变量','blueprint',[
      ['变量列表',list + mini('新建变量','@flVar='+vars.length,'plus')],
      [item ? '编辑定义' : '新建变量',definition]],
      act('应用到画布',update,'check','primary'),item ? '<h3>'+esc(name)+'</h3>' + stats([['范围',range],['类型',typ]]) +
      (range === '蓝图共享' ? mini('修改当前值','liveVariable','activity') : '') + row(act('读取',() => addNode('读取'+name,8),'plus') + act('写入',() => addNode('设置'+name,8),'plus')) +
      (extra.some(([x]) => x.includes(name)) ? muted('移除引用此变量的节点后可删除。') : act('删除变量',() => show({flVars:vars.filter((_,i) => i !== vi),flVar:0,flDirty:true}), 'trash','mini danger')) : muted('选择变量后，可在画布添加读取或写入节点。'))
  }
  if (id === 'liveVariable') {
    const format = s.flLiveFormat || 'CSV'
    const headers = s.flLiveHeaders || '包含'
    const part = s.flPart || '整个变量'
    return form('导出设置的当前值','variables',[
      ['生效中的共享值', stats([['导出格式',format],['列名',headers]]) + note('保存后，所有执行下次读取时都会使用新值。','warn')],
      ['写入范围',pick('Part',['整个变量','导出格式','列名']) + (part !== '列名' ? field('导出格式',pick('Format',['CSV','XLSX'],format)) : '') + (part !== '导出格式' ? field('列名',pick('Headers',['包含','省略'],headers)) : '')]],
      act('立即写入',() => show({flLiveFormat:part === '列名' ? format : s.flFormat || format,flLiveHeaders:part === '导出格式' ? headers : s.flHeaders || headers},'', '已更新共享值'),'save','primary'),
      '<h3>生效版本 v3</h3>' + stats([['初始值','CSV，含列名'],['使用中','#842']]) + act('恢复初始值',() => show({flLiveFormat:'CSV',flLiveHeaders:'包含',flFormat:'CSV',flHeaders:'包含'},'','已恢复初始值'),'refresh'))
  }

  const configNames = ['事件',testCommand?'执行项目命令':'调用代理',bi===0?'请求选择':'判断',bi===0?'读取任务':testCommand?'判断':'读取代理配置','主动结束',bi===0?'展示信息':bi===2?'请求选择':'编辑任务','主动结束']
  const nodeIndex = Math.min(s.flNode ?? (id==='blueprint' && bi===0?2:1),Math.max(0,base+extra.length-1))
  const currentName = nodeIndex < base ? configNames[nodeIndex] : extra[nodeIndex-base]?.[0] || '调用代理'
  function configurePage() {
    const nodeKind = s.flConfig || currentName
    const nodeChoices=[...new Set([currentName,nodeKind,'调用代理','继续会话','请求输入',...Object.values(nodeExamples)])]
    const searchNodes=`<div class="ex-search"><input data-ex-query type="search" aria-label="搜索节点类型" placeholder="搜索节点类型">
      <div class="ex-results" data-scroll="nodeKinds">${nodeChoices.map(name=>`<button data-ex-hit data-go="@flConfig=${esc(name)}" aria-pressed="${name===nodeKind}">${icon(name===nodeKind?'check':'right',15)}${esc(name)}</button>`).join('')}<small class="muted">没有匹配的节点类型</small></div></div>`
    const defaultLabel = graph.labels?.[nodeIndex] || (nodeKind===currentName ? [names[0],names[2],names[3],names[1],testCommand?'命令出错':'展示错误',names[4],bi===0?'取消导出':testCommand?'测试未通过':'结束分支'][nodeIndex] || nodeKind : nodeKind)
    const heading = field('节点标题',input('Label'+nodeKind,defaultLabel))
    const updateNode = () => {
      const labels = {...graph.labels,[nodeIndex]:val('Label'+nodeKind,defaultLabel)}
      show({[graphKey]:{...graph,labels},flUndo:[...s.flUndo||[],graph],flRedo:[],flDirty:true},'blueprint','已应用，保存后生效')
    }
    const sections = [['节点属性', heading]]
    const symbol = text => act(text, () => {
      const el = document.querySelector('[name="flPrompt"]')
      el.setRangeText('⟦'+text+'⟧',el.selectionStart,el.selectionEnd,'end')
      el.dispatchEvent(new Event('input',{bubbles:true}))
      el.focus()
    },'plus')
    if (['调用代理','继续会话','格式化文本'].includes(nodeKind)) {
      const prompt = field(nodeKind === '格式化文本' ? '文本模板' : '提示词模板', `<textarea name="flPrompt" rows="4">分析「⟦任务.标题⟧」的需求，列出可选的导出范围。\n⟦任务.内容⟧</textarea>`, '提示词引脚传入完整文本时优先使用连线。')
      sections[0][1] += nodeKind === '调用代理' ? field('代理',pick('Profile',['跟随项目','功能开发','代码审查'])) : nodeKind === '继续会话' ? note('沿用会话的代理、模型和工作目录。原会话不可用时走失败分支。') : ''
      sections.push(['具名输入',fields('flArgs',[['任务','任务']])], ['插入字段',prompt + row(symbol('任务.标题') + symbol('任务.内容') + symbol('任务.状态'))])
      if (nodeKind !== '格式化文本') sections.push(['具名输出',fields('flOutputs',[['候选项','文本','可选的导出范围']],false,false) + muted('未设置具名输出时可直接使用原始回复。')])
    } else if (nodeKind === '调用MCP工具') {
      sections.push(['服务与工具',pick('Mcp',['代码仓库','文档服务']) + mini('读取工具列表','!已读取 2 个工具','refresh') + pick('Tool',s.flMcp === '文档服务' ? ['search','get_page'] : ['list_issues','get_issue'])],['签名与类型',stats([['参数','project / text'],['返回值','items / object[]']]) + field('工具返回值',pick('Mapping',['自动映射','任务建议数组'])) + muted('其余复杂对象以 JSON 文本传递。')])
    } else if (nodeKind === '执行项目命令') sections.push(['项目命令', chooseCommand + muted('非零退出码走未通过分支，无法启动或超时走执行失败分支。')])
    else if (nodeKind === '事件' || kinds[0][2].split(' ').includes(nodeKind)) {
      const action = s.flEvent || (nodeKind.startsWith('任务')?'任务事件':'操作事件')
      sections.push(['事件来源',pick('Event',['操作事件','任务事件']) + (action === '操作事件' ? field('操作',pick('Operation',opList.map(x => x[0]),'导出确认')) : field('任务事件',pick('Change',['添加','编辑','状态变化','归档','恢复','删除'])) + field('来源', pick('Source',['不限','用户操作','蓝图操作'])) + (s.flChange && s.flChange !== '添加' ? field('变更前',pick('Before',['不限','未完成','进行中','已完成'])) : '') + (s.flChange !== '删除' ? field('变更后',pick('After',['不限','未完成','进行中','已完成'])) : ''))])
    } else if (nodeKind === '请求选择') sections.push(['候选项',dataType('Item','文本') + pick('Multiple',['单选','多选']) + (s.flMultiple === '多选' ? field('最少选择',input('Min','1','type="number" min="0"')) + field('最多选择',input('Max','','type="number" placeholder="全部"')) : '')])
    else if (nodeKind === '请求输入') sections.push(['回答字段',fields('flReply',[['回答','文本','']],true,false)])
    else if (nodeKind === '读取代理配置') sections.push(['代理配置',pick('ProfileRead',['功能开发','代码审查'])])
    else if (nodeKind === '展示信息') sections.push(['内容格式',pick('ShowFormat',['Markdown','纯文本'])])
    else if (nodeKind.includes('常量')) sections.push(['常量值',example('constant') + field('内容',input('Constant'))])
    else if (nodeKind==='搜索项目文件') sections.push(['搜索规则',example('by')+field('关键词',input('SearchText','exportRows'))])
    else if (nodeKind==='算术运算') sections.push(['计算规则',example('numeric')+example('math')])
    else if (nodeKind==='提取属性') sections.push(['读取属性',example('shape')+example('property')])
    else if (nodeKind==='转换类型') sections.push(['转换规则',example('inType')+example('outType')])
    else if (nodeKind==='比较') sections.push(['比较条件',example('compareType')+example('compare')])
    else if (nodeKind==='移除元素'||nodeKind==='数组排序') sections.push(['数组处理',example('item')+example(nodeKind==='移除元素'?'remove':'order')])
    else if (['展示差异','主动结束','构造数组','是否提供','条件选择'].includes(nodeKind)){
      const fieldKey=Object.keys(nodeExamples).find(k=>nodeExamples[k]===nodeKind)
      sections.push(['节点规则',example(fieldKey)])
    }
    else sections.push(['数据与控制',mini('配置条件与分支','conditions','branch') + mini('配置输入与输出','wiring','workflow')])
    const sample=nodeKind==='请求选择' ? flowNodeSample(v,s,null,
      nodeKind===currentName&&nodes[nodeIndex].inputs.includes('提示语') ? p=>inputValue(nodeIndex,p) : null) : ''
    return form('配置节点','blueprint',sections,act('应用到画布',updateNode,'check','primary'),sample + '<h3>节点类型</h3>' + searchNodes + mini('引脚与连线','wiring','network') + mini('条件与分支','conditions','branch'),nodeKind)
  }
  if (id === 'conditions') {
    const mode = s.flMode || '判断'
    const modes=['判断','多路分支','并发','自定义按钮','筛选数组','查找元素','数组排序','移除元素']
    if(mode==='数组排序'||mode==='移除元素'){
      return form('条件与分支','blueprint',[
        ['控制方式',pick('Mode',modes)],['数组处理',example('item')+(mode==='数组排序'?example('property')+example('order'):example('remove'))]],
        applying,'<h3>处理步骤</h3>'+path(['输入数组',mode,'输出数组'])+mini('配置引脚','wiring','workflow'))
    }
    const tests = s.flTests || ['任务状态','事件来源']
    const routes = s.flRoutes || ['开发','审查']
    const testForm = tests.map((name,i) => {
      const kind = s['flTest'+i] || name
      const text = kind === '文本', number = kind === '整数'
      return stack(row(`<b>条件 ${i+1}</b>` + glyph('close','移除条件',() => show({flTests:tests.filter((_,j) => j !== i)})), 'spread') +
        pick('Test'+i,['任务状态','事件来源','文本','整数'],name) + row(pick('Compare'+i,['等于','不等于',...text ? ['包含','开头是','结尾是'] : number ? ['大于','小于','大于等于','小于等于'] : []]) + (text || number ? input('Compare'+i,'','aria-label="比较值"') : pick('Value'+i,kind === '任务状态' ? ['未完成','进行中','已完成'] : ['用户操作','蓝图操作']))))
    }).join('')
    const predicate = ['判断','筛选数组','查找元素'].includes(mode)
    const keyed = mode === '多路分支'
    const routeForm = routes.map((name,i) => `<div class="fl-fieldhead">${input('Route'+i,name,'aria-label="分支名称"')}${keyed ? input('Match'+i,String(i),'aria-label="匹配值"') : '<span></span>'}${glyph('close','移除分支',() => show({flRoutes:routes.filter((_,j) => j !== i)}))}</div>`).join('')
    const body = predicate ? pick('Predicate',['组合条件',mode === '判断' ? '逻辑输入' : '元素相等']) + (s.flPredicate && s.flPredicate !== '组合条件' ? mini('设置输入','wiring') : pick('Logic',['全部满足','满足任意一个']) + testForm + act('添加条件',() => show({flTests:[...tests,'文本']}),'plus')) : (keyed ? field('匹配值类型',pick('Key',['文本','整数','优先级'])) : '') + (keyed && s.flKey === '优先级' ? path(['低','普通','高','其他']) : routeForm + act('添加分支',() => show({flRoutes:[...routes,'']}),'plus'))
    return form('条件与分支','blueprint',[
      ['控制方式', pick('Mode',modes) + (mode === '查找元素' ? pick('Result',['首个匹配项','首个下标']) : '')],
      [predicate ? '比较条件' : '执行出口',(mode==='筛选数组'?example('field'):'')+body]],applying,'<h3>执行路径</h3>' + path(predicate ? ['输入','判断','真 / 假'] : ['输入',mode,mode === '并发' ? '同时开始' : keyed ? '未命中走其他' : '可取消']) + mini('配置引脚','wiring','workflow'))
  }

  const preview = id === 'versions'
  const readonly = isRun || preview
  // 入口、数据准备、交互和去向按从左到右的顺序放置。出口和目标在各自列中保持同序。
  const lane = (title, subtitle, group, x, y, inputs, outputs, step, width=238) => ({title,subtitle,group,x,y,inputs,outputs,step,width})
  const question = bi===0
  const nodes = blank ? [] : [
    lane(names[0],bi===2?'项目操作':question?'任务操作':'任务事件',0,22,86,[],['继续',bi===2?'需求文档':question?'目标任务':'变更后'],0,158),
    lane(names[2],bi===2?'盘点代理':'功能开发 / Codex',1,243,127,['执行',bi===2?'需求':'任务',question?'参考任务':'代理'],
      ['成功','失败',question?'候选项':bi===2?'建议':'是否完成','错误信息','会话'],2),
    question ? lane(names[3],'请求选择',2,549,133,['执行','提示语','候选项'],['成功','取消','失败','所选内容','错误信息'],3,242) :
      lane(names[3],'条件判断',4,549,133,['执行',bi===2?'建议':'条件'],['真','假','失败','错误信息'],3,242),
    lane(names[1],bi===2?'项目文件':question?'任务信息':'用户新增',5,22,279,[],[bi===2?'需求内容':question?'参考任务':'开发代理'],1,158),
    lane('展示错误','主动结束',4,874,bi===2?365:328,['执行','结束原因'],[],6,176),
    lane(names[4],question?'展示信息':bi===2?'请求选择':'编辑任务',question||bi===2?2:3,874,43,['执行',question?'内容':bi===2?'候选项':'任务'],bi===2?['成功','取消','失败','所选内容','错误信息']:['成功','失败','错误信息'],4,198),
    lane(question?'取消导出':'结束分支','主动结束',4,874,bi===2?235:190,['执行','结束原因'],[],5,176),
  ]
  if(question)nodes[2].defaults={1:'请选择导出范围'}
  let baseEdges = blank ? [] : [
    [0,0,1,0],[0,1,1,1],[3,0,1,2],[1,0,2,0],[1,2,2,question?2:1],
    [2,0,5,0],[2,1,6,0],[2,2,4,0],[2,question?4:3,4,1],
  ]
  if (testCommand) {
    nodes[3]=lane(names[1],'条件判断',4,243,108,['执行','任务'],['真','假','失败','错误信息'],1)
    nodes[1]=lane('测试组件','执行项目命令',6,549,123,['执行'],['通过','未通过','执行失败','退出码','标准输出','错误输出','错误信息'],2,242)
    nodes[2]=lane(names[3],'条件判断',4,855,43,['执行','条件'],['真','假','失败','错误信息'],3,214)
    nodes[5]=lane(names[4],'编辑任务',3,1111,43,['执行','任务'],['成功','失败','错误信息'],4,198)
    nodes[6].title='测试未通过'
    nodes[6].y=220
    nodes[4].title='命令出错'
    baseEdges=[[0,0,3,0],[0,1,3,1],[3,0,1,0],[1,0,2,0],[1,1,6,0],[1,2,4,0],[1,6,4,1],[2,0,5,0]]
  }
  const phase = node => node.step < current ? '已完成' : node.step === current ? status : '未到达'
  const gkey = graphKey
  const snapshot = (data, patch = {}) => show({[gkey]:{...graph,...data},flUndo:[...s.flUndo || [],graph],flRedo:[],flDirty:true,...patch})
  const shift = undo => {
    const [from,to] = undo ? ['flUndo','flRedo'] : ['flRedo','flUndo']
    if (!s[from]?.length) return notice(undo ? '没有可撤销的修改' : '没有可重做的修改')
    show({[gkey]:s[from].at(-1),[from]:s[from].slice(0,-1),[to]:[...s[to] || [],graph],flDirty:true,flEdge:null})
  }
  if (!readonly) extra.forEach(([label,group,original],i) => {
    const outputs = {
      '请求选择':['成功','取消','失败','所选内容','错误信息'],
      '请求输入':['成功','取消','失败','回答','错误信息'],
      '执行项目命令':['通过','未通过','执行失败','退出码','标准输出','错误输出','错误信息'],
      '判断':['真','假','失败','错误信息'],'主动结束':[],'并发':['分支 1','分支 2'],
      '调用代理':['成功','失败','会话','原始回复','错误信息'],
    }
    const action=[1,2,3,4,6,7].includes(group)
    const inputs={'请求选择':['执行','提示语','候选项'],'请求输入':['执行','提示语'],'调用代理':['执行','代理','提示词'],
      '继续会话':['执行','会话','提示词'],'获取会话代理':['会话'],'设置任务会话':['执行','任务','会话'],'判断':['执行','条件']}
    const n = original || lane(label,kinds[group][0],group,0,0,inputs[label] || (group===0?[]:action?['执行','输入']:['输入']),
      outputs[label] || (group===0?['继续','目标任务']:action?['成功','失败','输出']:['输出']),-1)
    nodes.push({...n,x:24+i%4*272,y:(blank?45:485)+230*Math.floor(i/4)})
  })
  nodes.forEach((n,i) => {if (graph.labels?.[i]) n.title=graph.labels[i]})
  const node = nodes[nodeIndex] || nodes[0]
  const allEdges = [...baseEdges,...graph.links]
  const edges = allEdges.map(([a,p,b,q], i) => ({a,p,b,q,i,exec:flowPortType(nodes[a].outputs[p])==='执行',fail:['失败','执行失败'].includes(nodes[a].outputs[p]),cancel:['取消','假','未通过'].includes(nodes[a].outputs[p])})).filter(e => !graph.cut.includes(e.i) && !graph.removed.includes(e.a) && !graph.removed.includes(e.b))
  const unlink = i => snapshot({cut:[...graph.cut,i]}, {flEdge:null})
  function inputValue(i,pin) {
    const key=pin.index
    const edge=edges.find(e=>!e.internal&&e.b===i&&e.q===key)
    const source=edge && nodes[edge.a].title+' / '+nodes[edge.a].outputs[edge.p]
    const saved=graph.values?.[i]?.[key]
    const value=saved===undefined?nodes[i].defaults?.[key]:saved
    const activate=()=>{
      if(edge)return id==='blueprint'?selectNode(edge.a):show({flNode:edge.a,flEdge:null},'blueprint')
      if(pin.type==='会话')return show({flPort:{...pin,node:i}})
      flowEditValue(pin,value,next=>snapshot({
        values:{...graph.values,[i]:{...graph.values?.[i],[key]:next}}
      },{flNode:i,flEdge:null,flPort:null}))
    }
    return flowInputButton(pin,value,readonly?'':`data-go="" ${command(activate)}`,source)
  }
  if(id==='nodeConfig')return configurePage()
  const previewSize = stats([['节点',nodes.length-graph.removed.length],['连线',edges.length],['变量',vars.length]])
  const saved = s['flSaved'+bi] || (store && bi === 0 ? 4 : version)
  const save = () => show({flDirty:false,['flSaved'+bi]:saved + 1},'', '已保存 v'+(saved+1)+'，空闲后生效')
  const step = Math.min(s.flStep ?? (id === 'runStep' || id === 'runLogs' ? 2 : current),current)
  const chooseStep = j => show({flStep:j,flInspector:true,flEdge:null,...(id==='run' && s.flZoom>100?focusNode(nodes.findIndex(n=>n.step===j)):{})})
  const goStep = (j, target) => show({flStep:j,runId:rid},target)
  const visitList = steps.map((name,i) => `<button class="fl-visit ${step === i ? 'is-on' : ''}" ${command(() => chooseStep(i))}>
    ${icon(i < current || done ? 'done' : failure ? 'error' : waiting ? 'clock' : 'running',16)}
    <span>${name}${muted('第 '+(i+1)+' 步 / '+(i===current?status:'已完成'))}</span></button>`).join('')
  const branch = 'a17c2'
  const answer = waiting ? primary('回答请求',rid === 840 ? 'answerMany' : 'answer','session') : ''
  const editRun = act('编辑蓝图',() => editBP(bi),'edit')
  const finishRun = () => {
    if (waiting) {
      s.tkAnswers ||= {}
      s.tkAnswers[rid===842?'answer':'answerMany']='执行已停止'
      s.pending--
      if (rid===842) {
        const current = s.tasks.find(t=>t.id===128)
        if (current) current.progress=''
      }
    }
    show({['flStop'+rid]:true,flStopping:''},'', '已停止'+s.flStopping)
  }
  const stop = s.flStopping ? note(stack(`<b>停止${s.flStopping}？</b>` + (s.flStopping === '本次执行' ? '此执行的全部分支和待回答请求将结束。' : '上游、下游的全部未结束执行和并行分支都会停止。') + '已产生的修改会保留。' + row(act('取消', () => show({flStopping:''})) + act('确认停止', finishRun,'stop','danger'))),'warn') : ''
  const stopButtons = (!done && !failure && !stopped ? act('停止执行',() => show({flStopping:'本次执行'}),'stop','mini danger') : '') + act('停止事件链',() => show({flStopping:'整条事件链'}),'stop','mini')
  const retry = label => act(label,() => {
    const num=rid===839?841:(s.tkRuns?.[0]?.num||842)+1
    const index=label==='从头执行'?0:current
    if (num!==841) {
      s.tkRuns ||= []
      s.tkRuns.unshift({num,graph:bpName,ver:version,task:task?taskId:0,status:'执行中',time:'刚刚',step:steps[index],no:index+1,date:'2026-12-29'})
    }
    show({runId:num,flStep:index,flStopping:'',flEdge:null},'run','已创建重试执行 #'+num)
  },'refresh',label === '从失败处继续' ? 'primary' : 'mini')
  const code = text => `<pre class="fl-code">${esc(text)}</pre>`
  const answerData = s.tkAnswers?.answer || '尚未回答'
  const directory=s.projectPaths[s.project]
  const clock=rid===831?'10:36':testCommand?'09:40':'09:42'
  const logs = [
    [clock+':01','接收事件，已创建执行 #'+rid],
    [clock+':02',bi === 2 ? '读取需求文档' : '已获取任务内容'],
    [clock+':03',testCommand?'开始执行测试命令':'请求代理，工作目录 '+directory],
    [rid===839?'10:12:03':clock+':19',failure ? reason : waiting ? '收到候选项，等待用户选择' : status],
  ]
  const logView = `<div class="fl-log">${logs.map(([t,line]) => `<div><time>${t}</time><span>${esc(line)}</span></div>`).join('')}</div>`
  if (id === 'runStep' || id === 'runLogs' || id === 'runFailure') {
    const which = id === 'runFailure' ? current : step
    const titleText = '执行 #'+rid+' / '+bpName+' v'+version
    const side = '<h3>到达记录</h3>'+row(badge('分支 '+branch,'info') + badge('第 '+(which+1)+' 步')) + visitList + row(eventLink() + mini('历史记录','history','history'))
    if (id === 'runFailure') return form('执行失败','history',[
      ['失败位置',row(badge('第 '+(current+1)+' 步','bad')+'<b>'+steps[current]+'</b>')+note(reason,'bad')+stats([['分支',branch],['任务',task || '项目操作'],['时间',rid===830?'09:40:00':rid === 836 ? '17:41:02' : '10:25:03']]) + row(runLink('查看日志',rid,'runLogs')+runLink('定位画布',rid))],
      ['重试范围', muted('从失败处继续会保留已经完成的步骤。从头执行会重新处理整个事件。')+row(retry('从头执行')+retry('从失败处继续'))+more('仍有分支在等待汇合',muted('其他分支都在等待汇合时，可只重试失败分支。')+retry('重试失败分支'))],
      ['事件链',row(stopButtons + eventLink('查看事件'))+stop]],
      rid===839 ? runLink('查看已有重试 #841',841) : runLink('返回执行画布',rid),'<h3>受影响的路径</h3>'+path(steps)+logView,titleText)
    const payload = which===2 && testCommand ? {命令:'单元测试',工作目录:directory} : which === 2 ? {任务:task || '项目盘点',代理:'功能开发',超时秒数:1800} : which === 3 ? {提示语:'请选择导出范围',候选项:['当前筛选结果','全部订单']} : {任务:task || '项目盘点'}
    const result = testCommand && failure && which===current ? {退出码:1,错误信息:reason} : failure && which===current ? {错误信息:reason} : which===2 && bi===1 ? {状态:status} : which === 2 ? {候选项:['当前筛选结果','全部订单'],会话:'dev-128'} : which === 3 ? {所选内容:answerData} : {状态:which===current?status:'已完成'}
    const json = data => code(JSON.stringify(data,null,2))
    const data = more('本次输入',json(payload),true)+more('本次输出',json(result),true)+more('同步函数取值',json({项目名称:s.project,工作目录:directory}))
    const call = stats([['来源','指定配置 / 功能开发'],['客户端','Codex'],['请求模型','gpt-5.4'],['报告模型','gpt-5.4'],['超时','1,800 秒'],['调用次数','1 次'],['自动修正','0 次'],['用量上报','1 / 1'],['耗时','16.2 秒']]) + more('词元用量',stats([['输入','3,276'],['缓存命中','1,024'],['输出','684'],['推理','192'],['总计','3,960']])) + more('本次提示词', code(bi===1?'处理任务「'+task+'」。':'分析「订单列表支持导出 CSV」的需求，列出可选的导出范围。')) + more('调用选项与扩展',json({目录:directory,技能:['代码规范'],MCP服务:['代码仓库']}))
    const summary = failure ? note(reason,'bad') : note(which === 2 && bi===0 ? '根据当前列表的筛选条件，整理了两种可选的导出范围。' : steps[which]+'，'+(which===current ? status : '已完成'))
    if (id === 'runStep') return form(steps[which] || '步骤详情','run',[
      ['执行说明',row(badge(which===current?status:'已完成',which===current?statusTone:'ok') + badge('分支 '+branch) + (which===current?answer:'')) + summary],
      ['输入与输出',data],
      [which===2 && !testCommand?'代理调用':'节点配置',which===2 && !testCommand ? call : stats([['节点',steps[which]],['运行版本','v'+version],['到达次数','1 次']])]],
      primary('查看日志','runLogs','terminal'),side,titleText)
    return form('输出与日志','run',[
      ['运行日志',logView + (failure ? note(reason,'bad') : '')],
      ['步骤输出',pick('Log',['执行说明','原始回复','命令输出']) + (s.flLog === '命令输出' ? code(testCommand ? '$ npm test\n'+reason+'\nexit 1' : '$ go test ./...\n' + (failure ? 'context deadline exceeded\nexit 1' : 'ok  yunzhou/orders  0.843s\nexit 0')) : s.flLog === '原始回复' ? json(result) : summary)],
      ['输入与输出',data]],primary('调用详情','runStep','eye'),side,titleText)
  }
  if (id === 'groups') {
    const members = (s.flMultiIds?.length>1 ? s.flMultiIds : graph.group?.members || [1,2]).filter(i=>nodes[i])
    return form('分组与组合','blueprint',[
      ['选中节点',field('组名',input('Group','确认导出'))+row(members.map(i => badge(nodes[i]?.title || '节点','info')).join('')) + pick('GroupMode',['折叠为组合','仅分组'])],
      ['外部引脚',s.flGroupMode === '仅分组' ? muted('节点和连线仍显示在原位置。') : ['执行入口','代理提示词','选择提示语','所选内容'].map((label,i) => stack(field(i===0?'执行输入':i===3?'文本输出':'文本输入',input('Boundary'+i,label)) + row(check('Hide'+i,'隐藏') + (i===1||i===2 ? check('Merge'+i,'合并输入') : '')))).join('') + more('共用输入',field('合并后的名称',input('Common','任务描述')) + pick('Origin',['任务内容','不连接外部来源']) + pick('CommonRule',['允许省略','设置默认值']))]],
      act('应用到画布',() => show({[gkey]:{...graph,group:{name:val('Group','确认导出'),members,folded:s.flGroupMode!=='仅分组'}},flNode:members[0],flInside:false,flMulti:false,flDirty:true},'blueprint'),'check','primary'),
      '<h3>组合边界</h3>' + path(['执行入口','确认导出','所选内容']) + muted('同类型的数据输入可以合并。隐藏引脚只会改变外观。') + act('原位展开',() => show({[gkey]:{...graph,group:null},flInside:false,flDirty:true},'blueprint'),'layers'))
  }
  if (id === 'wiring') {
    const defs = [['任务','任务','目标任务'],['代理','代理','开发代理'],['模型','文本','继承代理配置'],['提示词','文本','使用模板'],['MCP 服务','文本数组','继承代理配置'],['技能','文本数组','继承代理配置'],['工作目录','文本','项目根目录'],['超时秒数','整数','1800']]
    const pin = s.flPin || '任务'
    const [,t,hint] = defs.find(([p]) => pin===p)
    const inherit = ['模型','MCP 服务','技能'].includes(pin)
    const labels = inherit ? ['继承代理配置','单独指定'] : ['允许省略','设置默认值']
    const rows = edges.map(e => row(badge(e.exec?'执行':'数据',e.exec?'':'info') + esc(nodes[e.a].title+' / '+nodes[e.a].outputs[e.p]+' → '+nodes[e.b].title+' / '+nodes[e.b].inputs[e.q]) + glyph('close','断开连线',() => unlink(e.i)), 'fl-wire')).join('')
    const destinations=[0,1,2].map(p=>nodes[edges.find(e=>e.a===2&&e.p===p)?.b]?.title)
    const reconnect = i => snapshot({cut:graph.cut.filter(x => x!==i)})
    return form('引脚与连线','blueprint',[
      ['连线',(bi===0 && !graph.removed.includes(2) ? flowNodeSample(v,s,destinations,p=>inputValue(2,p)) : '') + rows + row(graph.cut.map(i => act('重连 '+nodes[allEdges[i][0]].outputs[allEdges[i][1]],() => reconnect(i),'plus')).join('') + mini('添加匹配节点','palette','plus'))],
      ['输入规则',pick('Pin',defs.map(([p])=>p)) + stats([['数据类型',t],['当前来源',hint]]) + field('未收到连线值时',pick('PinRule'+pin,labels)) + (s['flPinRule'+pin] === labels[1] ? t==='代理' ? pick('FallbackAgent',['功能开发','代码审查']) : t==='任务' ? pick('FallbackTask',['#128','#127']) : t==='文本数组' ? row(check('Repo','代码仓库')+check('Docs','文档服务')) : input('Default'+pin,hint,'aria-label="默认值"') : '')],
      ['展开任务字段',row(['标题','内容','任务状态','标识'].map((x,i) => check('Expand'+i,x,i<2)).join('')) + muted('完整输出保留，取消勾选会移除对应引脚和连线。')]],
      applying,'<h3>连线类型</h3>' + muted('箭头决定执行顺序，圆形引脚传递单个值，方形引脚传递数组。') + mini('配置节点','nodeConfig','settings'))
  }
  if (id === 'diagnostics') {
    const issues = [['输入类型不匹配','候选项需要文本数组，当前收到文本。','检查引脚','wiring'],['操作参数已变更','导出格式的类型已变更，保存后使用新定义。','编辑操作','operationEdit'],['可能反复触发','蓝图同时监听和触发「导出确认」，请检查结束条件。','查看条件','conditions']]
    return form('检查蓝图','blueprint',issues.map(([name,desc,label,target],i) => [name,row(badge(i===0?'需修复':'提醒',i===0?'bad':'warn') + (i===0?'选择导出范围':'导出确认')) + muted(desc) + row(mini(label,target,'target') + (i===1 ? act(s.flCleared?'已移除失效连线和输入':'移除失效连线和输入',() => show({flCleared:true,flDirty:true}),'close') : ''))]),
      act('重新检查',() => show({},'blueprint','已重新检查蓝图'),'check','primary'),'<h3>'+esc(bpName)+'</h3>'+previewSize+mini('对比新版','versionDiff','history'))
  }
  const viewing = +(s.flView || version)
  const revisions = Array.from({length:saved},(_,i) => 'v'+(saved-i))
  if (id === 'versionDiff') {
    const draft = s.flDiff === '草稿冲突'
    const baseRevision = s.flCompare || revisions.find(x => x !== 'v'+viewing)
    return form('版本差异','versions',[
      ['比较范围',pick('Diff',['历史版本','草稿冲突']) + (draft ? note('其他人已保存新版。保存整份草稿会沿用你的内容，双方修改不会自动合并。','warn') : field('比较基准',pick('Compare',revisions.filter(x=>x!=='v'+viewing),baseRevision))) + path(draft ? ['v'+saved,'当前草稿'] : [baseRevision,'v'+viewing])],
      ['节点与变量',more('修改「分析导出范围」的提示词',`<div class="fl-diff"><del>列出可选范围。</del><ins>列出筛选结果和全部订单两种范围。</ins></div>`,true) + row(badge('新增','ok') + '变量「导出设置」') + row(badge('移除','bad') + '节点「请求输入」')],
      ['连线与组合',row(badge('新增','ok') + '数据线，候选项 → 请求选择') + row(badge('修改','info') + '组合「确认导出」的外部引脚')]],
      draft ? act('将草稿保存为新版',()=>show({['flSaved'+bi]:saved+1,flDirty:false},'blueprint'),'save','primary') : primary('预览 v'+viewing,'versions','eye'),
      draft ? '<h3>另一种处理方式</h3>' + more('载入新版',note('未保存的修改将被丢弃。','warn') + act('丢弃草稿并载入',()=>show({flDirty:false,[gkey]:null},'blueprint'),'refresh','danger')) : previewSize)
  }

  // 坐标在同一个 SVG 视口中，缩放、平移和拖动均沿用引脚坐标。
  const coords = nodes.map((n,i) => graph.positions[i] || [n.x,n.y])
  const members = graph.group?.members.filter(i=>!graph.removed.includes(i)) || []
  const folded = members.length>1 && graph.group.folded && !s.flInside
  const leader = members[0]
  if (folded) {
    const box = nodes[leader]
    box.title = graph.group.name
    box.subtitle = members.length+' 个节点'
    box.inputs = []
    box.outputs = []
    for (const e of edges) {
      const from=members.includes(e.a), to=members.includes(e.b)
      if (from && to) e.internal=true
      else if (to) {
        e.b=leader
        e.q=box.inputs.push(e.exec?'执行':'输入')-1
      } else if (from) {
        e.a=leader
        e.p=box.outputs.push(e.exec ? e.fail?'失败':e.cancel?'取消':'成功' : '输出')-1
      }
    }
  }
  const selected = isRun ? nodes.findIndex(n => n.step === step) : nodeIndex
  const selectedEdge = edges.find(e => e.i === s.flEdge && !e.internal)
  const multi = !readonly && s.flMulti
  const selectedIds = (multi ? s.flMultiIds || [] : [selected]).filter(i => nodes[i] && !graph.removed.includes(i))
  const indices = nodes.map((_,i) => i).filter(i => !graph.removed.includes(i) && (!folded || !members.includes(i) || i===leader))
  const layouts = nodes.map(flowNodeLayout)
  const zoom = s.flZoom || 100
  const width = testCommand ? 1332 : 1094, height = Math.max(454,...indices.map(i=>coords[i][1]+layouts[i].height+22))
  const centered = (i,scale) => {
    if (!coords[i] || scale<=100) return [0,0]
    const [x,y]=coords[i]
    return [(width/2-x-layouts[i].width/2)*scale/100,(height/2-y-layouts[i].height/2)*scale/100]
  }
  const focusNode = i => {
    const scale = Math.max(zoom,145)
    return {flZoom:scale,flPan:centered(i,scale),flLocate:false}
  }
  const selectNode = i => {
    if (multi) return show({flMultiIds:selectedIds.includes(i) ? selectedIds.filter(j => j!==i) : [...selectedIds,i]})
    if (isRun && nodes[i].step > current) return notice('本次执行还未到达这里')
    const focus = s.flLocate || zoom>100 ? focusNode(i) : {}
    show({...focus,...isRun ? {flStep:nodes[i].step} : {flNode:i,flConfig:null},flEdge:null,flInspector:true})
  }
  const configure = () => readonly ? go(isRun?'runStep':'versionDiff') : show({flNode:nodeIndex,flConfig:null},'nodeConfig')
  const zoomBy = n => {
    const scale = Math.min(300,Math.max(40,zoom+n))
    show({flZoom:scale,flPan:centered(selected,scale)})
  }
  const fit = () => show({flZoom:100,flPan:[0,0]})
  const [px,py] = s.flPan || [0,0]
  const transform = (x,y) => `translate(${x+width/2} ${y+height/2}) scale(${zoom/100}) translate(${-width/2} ${-height/2})`
  const lineD = ({a,p,b,q}) => {
    const from=layouts[a].sides[1].pins[p], to=layouts[b].sides[0].pins[q]
    const x=coords[a][0]+from.x, y=coords[a][1]+from.y
    const tx=coords[b][0]+to.x, ty=coords[b][1]+to.y
    if (tx-x>20) {
      const mid=(x+tx)/2
      return `M${x} ${y}C${mid} ${y} ${mid} ${ty} ${tx} ${ty}`
    }
    const route=Math.max(coords[a][1]+layouts[a].height,coords[b][1]+layouts[b].height)+22
    return `M${x} ${y}h14q12 0 12 12V${route-12}q0 12 -12 12H${tx-14}q-12 0 -12 -12V${ty+12}q0 -12 12 -12H${tx}`
  }
  const wires = edges.filter(e=>!e.internal).map(e => {
    const tone=e.fail?'fail':e.cancel?'cancel':e.exec&&layouts[e.a].sides[1].exec.length>1?'success':''
    const used=isRun&&nodes[e.b].step<=current
    const label=nodes[e.a].outputs[e.p]+' → '+nodes[e.b].title+' / '+nodes[e.b].inputs[e.q]
    return `<g class="fl-edge ${e.exec?'exec':'data'} ${tone} ${s.flEdge===e.i?'active':''} ${used?'used':''}" data-edge="${e.i}" ${command(() => show({flEdge:e.i,flInspector:true}))}>
      <title>${esc(label)}</title><path d="${lineD(e)}"/><path class="fl-hit" d="${lineD(e)}"/></g>`
  }).join('')
  const matching = (first,second) => first.right !== second.right && first.node!==second.node &&
    (first.type===second.type || [first.type,second.type].includes('数据') && ![first.type,second.type].some(t=>t==='执行'||t==='会话'))
  const picked = !readonly && s.flPort
  const connect = (first,second) => {
    if (!matching(first,second)) return notice('请选择另一侧同类型的引脚')
    const [out,target] = first.right ? [first,second] : [second,first]
    const exec = out.type==='执行'
    const previous = edges.filter(e => exec ? e.a===out.node && e.p===out.index : e.b===target.node && e.q===target.index)
    snapshot({
      cut:[...graph.cut,...previous.map(e=>e.i)],
      links:[...graph.links,[out.node,out.index,target.node,target.index]]
    },{flPort:null,flEdge:allEdges.length})
  }
  function card(i) {
    const n = nodes[i], [x,y] = coords[i]
    const focused = !selectedEdge && selectedIds.includes(i)
    const tone = isRun ? n.step < current ? 'ok' : n.step===current ? statusTone : 'muted' : ['blue','purple','gold','cyan','pink','green','neutral'][i%7]
    const glyph=n.group===4&&n.outputs.length===0?'stop':kinds[n.group][1]
    const renderPin=pin=>{
      const {index,right,label,type}=pin
      const endpoint={...pin,node:i}
      const chosen=picked && picked.node===i && picked.index===index && picked.right===right
      const linked=edges.some(e=>!e.internal && (right?e.a===i&&e.p===index:e.b===i&&e.q===index))
      const choose=()=>{
        if (readonly) return notice(label+' / '+type)
        if (chosen) return show({flPort:null})
        if (picked && picked.right!==right) return connect(picked,endpoint)
        show({flPort:endpoint})
      }
      return `data-fl-pin="${i},${index},${+right}" data-linked="${linked}" data-pick="${chosen?'selected':picked&&matching(picked,endpoint)?'match':''}" ${command(choose)}`
    }
    return flowNodeCard(v,{...n,focused,tone,glyph,subtitle:isRun?phase(n):n.subtitle},layouts[i],renderPin,
      `transform="translate(${x} ${y})" data-fl-node="${i}" ${command(() => selectNode(i))}`,pin=>inputValue(i,pin))
  }
  const lanes = D ? [['触发与输入',5,194],['处理',216,290],['交互',523,292],['结果',834,width-840]].map(([label,x,w],i) => `<rect class="fl-lane" x="${x}" y="5" width="${w}" height="${height-10}" rx="16"/><text class="fl-lane-label" x="${x+16}" y="28">${num(i)}　${label}</text>`).join('') : ''
  let group = ''
  if (members.length>1 && !folded) {
    const left = Math.min(...members.map(i=>coords[i][0]))-13
    const top = Math.min(...members.map(i=>coords[i][1]))-34
    const right = Math.max(...members.map(i=>coords[i][0]+layouts[i].width))+13
    const bottom = Math.max(...members.map(i=>coords[i][1]+layouts[i].height+13))
    group = `<rect class="fl-boundary" x="${left}" y="${top}" width="${right-left}" height="${bottom-top}" rx="15"/><text x="${left+12}" y="${top+20}" class="fl-lane-label">${esc(graph.group.name)}</text>`
  }
  const svg = `<svg class="fl-map" viewBox="0 0 ${width} ${height}" aria-label="蓝图节点与连线">
    <g class="fl-pan" transform="${transform(px,py)}">${lanes}${group}${wires}${indices.map(card).join('')}</g></svg>`
  const copy = () => !selectedIds.length ? notice('请先选中节点') : show({flClip:selectedIds.map(i => [nodes[i].title,nodes[i].group,{...nodes[i],defaults:{...nodes[i].defaults,...graph.values?.[i]}}])},'','已复制选中节点')
  const paste = () => s.flClip ? snapshot({extra:[...extra,...s.flClip]},{flNode:nodes.length,flMulti:false,flConfig:null}) : notice('请先复制节点')
  const remove = () => selectedEdge ? unlink(selectedEdge.i) : snapshot({removed:[...graph.removed,...selectedIds]}, {flNode:indices.find(x => !selectedIds.includes(x)) ?? 0,flMulti:false})
  const panel = () => show({flInspector:s.flInspector===false})
  const full = () => show({flFull:!s.flFull})
  const zoomTools = row(glyph('minus','缩小',() => zoomBy(-15)) + act(zoom+'%',fit,'','mini ghost') + glyph('plus','放大',() => zoomBy(15)) + glyph('expand','适应画布',fit) + glyph('grid','缩略图',() => show({flMini:!s.flMini}),s.flMini) + glyph('info','画布说明',() => show({flHelp:!s.flHelp}),s.flHelp), 'fl-zoom')
  const shrink = glyph(s.flFull?'shrink':'fullscreen',s.flFull?'退出全屏':'全屏',full,s.flFull)
  const editTools = readonly ? '' : row(mini('节点库','palette','plus') + glyph('undo','撤销 Ctrl+Z',() => shift(true)) + glyph('redo','重做 Ctrl+Y',() => shift(false)) + glyph('cursor','多选',() => show({flMulti:!multi,flMultiIds:[selected]}),multi) + glyph('layers','分组与组合',() => go('groups')) + glyph('copy','复制节点',copy) + glyph('paste','粘贴',paste) + glyph('trash','删除所选',remove), 'fl-tools')
  const nav = row((readonly ? preview ? mini('版本差异','versionDiff','git') : mini('执行记录','history','history') + mini('日志','runLogs','terminal') : mini('变量','variables','cube')+mini('历史','versions','history') + mini('执行记录','history','activity')) + glyph('target','定位节点',() => show({flLocate:!s.flLocate}),s.flLocate) + glyph('dock','显示或隐藏详情',panel,s.flInspector!==false)+shrink, 'fl-tools')
  const portsHint = picked ? note(row(badge(picked.label+' / '+picked.type,'info')+'选择高亮引脚完成连接' + act('取消',()=>show({flPort:null})) + act('引脚设置',()=>show({flPort:null},'wiring'),'settings'))) : ''
  const groupTools = members.length > 1 ? row(badge(graph.group.name,'info') + (graph.group.folded ? act(folded?'进入组合':'返回蓝图',()=>show({flInside:folded,flNode:leader}),'layers') : '') + mini('管理外部引脚','groups','network') + act(graph.group.folded?'原位展开':'取消分组',()=>snapshot({group:null},{flInside:false})), 'fl-locate') : ''
  const controls = row(editTools + nav,'spread fl-bar') + groupTools + portsHint
  const list = indices.map(i => `<button class="fl-visit ${selected===i?'is-on':''}" ${command(() => selectNode(i))}>${icon(kinds[nodes[i].group][1],16)}${esc(nodes[i].title)}</button>`).join('')
  const help = s.flHelp ? note('拖动空白处平移，按住 Ctrl 滚动缩放。点击节点查看详情，点击线条查看两端。' + (readonly ? '' : '点选两个匹配引脚或从一个引脚拖向另一个引脚完成连接。双击空白处添加节点。')) : ''
  const locate = s.flLocate ? row(list,'fl-locate') : ''
  const minimap = s.flMini ? `<svg class="fl-minimap" viewBox="0 0 ${width} ${height}">${indices.map(i => `<rect width="${layouts[i].width}" height="${layouts[i].height}" x="${coords[i][0]}" y="${coords[i][1]}" rx="14" fill="${selected===i?'var(--accent)':'var(--muted)'}" ${command(()=>selectNode(i))}/>`).join('')}</svg>` : ''
  const workspace = `<div class="fl-space">${indices.length ? svg : stack('<h2>从一个事件开始</h2>'+primary('添加节点','palette','plus'))}${minimap}</div>`
  const key = row('<span class="fl-key exec">执行线</span><span class="fl-key data">数据线</span>' + (bi===0?'<span class="fl-key cancel">取消</span><span class="fl-key fail">失败</span>':''),'fl-legend')
  const inspect = () => {
    if (selectedEdge) {
      const {a,b,p,q,i,exec} = selectedEdge
      return '<h3>'+(exec?'执行线':'数据线')+'</h3>'+path([nodes[a].title+' / '+nodes[a].outputs[p],nodes[b].title+' / '+nodes[b].inputs[q]])+(readonly ? '' : act('断开连线',() => unlink(i),'close','danger'))
    }
    if (preview) return '<h3>版本历史</h3>' + revisions.map((x,i) => `<button class="fl-visit ${x==='v'+viewing?'is-on':''}" data-go="@flView=${x.slice(1)}"><b>${x}</b><span>12 月 ${28-i} 日</span>${x==='v'+version?badge('生效','ok'):i===0?badge('最新','info'):''}</button>`).join('') + previewSize + more('所选节点',esc(node?.title || '')+muted(node?.subtitle || '')) + mini('对比版本','versionDiff','git')
    if (isRun) return row(badge(status,statusTone)+badge('分支 '+branch)) + '<h3>'+steps[step]+'</h3>' + (step===current ? answer + (failure ? note(reason,'bad') + primary('查看重试方式','runFailure','refresh') : waiting ? muted('等待用户选择，回答后自动继续。') : '') : badge('已完成','ok')) +
      row(act('步骤详情',()=>goStep(step,'runStep'),'eye') + mini('输出与日志','runLogs','terminal')) + more('执行步骤',visitList,!B && !E) + more('相关事件与任务',stack(eventLink() + (task ? act(task,()=>show({taskId:taskId},'task'),'file') : '') + (rid === 841 ? runLink('原始执行 #839',839,'runFailure') : '') + mini('下游事件','events','network'))) + more('变量',stats(vars.map(([n,,,x]) => [n,x])))
    if (!node || !indices.length) return '<h3>画布概览</h3>'+previewSize+mini('管理操作','operations')+mini('类型目录','types')
    if (multi) return '<h3>已选 '+selectedIds.length+' 个节点</h3>'+muted('继续点选节点即可加入或移出。')+mini('分组与组合','groups','layers') + act('完成选择',() => show({flMulti:false}),'check')
    const out=layouts[nodeIndex].sides[1]
    const links=out.exec.map(({label,index})=>{
      const edge=edges.find(e=>e.a===nodeIndex && e.p===index && !e.internal)
      const target=edge?nodes[edge.b].title:'未连接'
      return `<button class="fl-branch-link" ${command(()=>edge?show({flEdge:edge.i}):go('wiring'))}><span>${esc(label)}</span>${icon('arrow',14)}<span>${esc(target)}</span></button>`
    }).join('')
    return row(badge(kinds[node.group][0],'info')+glyph('float','浮动或停靠详情',() => show({flFloat:!s.flFloat}),s.flFloat),'spread') +
      '<h3>'+esc(node.title)+'</h3>' + muted(node.subtitle) + row(act('配置节点',configure,'settings','primary') + glyph('copy','复制',copy) + glyph('trash','删除',remove)) +
      (links ? '<div class="fl-branch-list"><h4>执行出口</h4>'+links+'</div>' : '') +
      more('数据引脚',stats([['输入',layouts[nodeIndex].sides[0].data.map(p=>p.label).join('、')||'无'],['输出',out.data.map(p=>p.label).join('、')||'无']]),!E) +
      row(mini('连线设置','wiring','network')+mini('条件','conditions','branch')) + more('蓝图概览',previewSize + row(mini('操作','operations') + mini('类型','types')))
  }
  const runTitle = '执行 #'+rid+' / '+bpName
  const sub = isRun ? 'v'+version+'　'+status+'　'+task : preview ? '只读预览 v'+viewing : (enabled(bi)?'已启用':'已停用') + '　v'+version+' 生效' + (saved!==version?'，v'+saved+' 空闲后生效':'') + (s.flDirty?'　未保存':'')
  const restore = s.flRestore ? note(stack('使用当前项目的操作和类型检查旧图，原有版本和未保存草稿都会保留。'+row(act('取消',()=>show({flRestore:false})) + act('恢复 v'+viewing+' 为新版本',()=>show({['flSaved'+bi]:saved+1,flRestore:false},'blueprint','已恢复为新版本'),'undo','primary')))) : ''
  const actions = isRun ? stopButtons + editRun : preview ? mini('返回编辑器','blueprint','left')+(viewing!==saved ? act('恢复为新版本',()=>show({flRestore:true}),'undo','primary') : '') : mini('目录','blueprints','left')+toggle(bi)+mini('检查','diagnostics','check')+act('保存蓝图',save,'save','primary')
  const header = title(isRun?runTitle:preview?bpName+' / 版本历史':bpName,actions,sub)
  const navigator = isRun ? visitList : list
  const tree = `<div class="fl-tree stack"><h3>${isRun?'执行步骤':'节点'}</h3>${navigator}</div>`
  const inspector = s.flInspector === false ? '' : `<aside class="fl-inspector stack ${s.flFloat?'fl-floating':''}" data-scroll="flInspector">${inspect()}</aside>`
  const consoleLine = B ? `<div class="fl-console">${icon('terminal',15)}${isRun?logs.at(-1).join('  '):'画布  /  '+indices.length+' 节点  /  '+edges.length+' 条连线'}${isRun?mini('打开日志','runLogs'):mini('检查问题','diagnostics')}</div>` : ''
  const map = `<div class="fl-editor">${workspace}${row(key+zoomTools,'spread fl-bottom')}</div>`
  const next = D && !preview ? row(path(isRun?steps:['事件入口','处理','交互与结果']) + (isRun ? answer || mini('步骤详情','runStep','eye') : mini('检查连线','wiring','network')),'spread fl-route') : ''
  const body = B ? tree+map+inspector : E ? `<div class="fl-focus">${inspector}${tree}</div>`+map : C ? `<div class="fl-paper">${row(navigator,'fl-index')}${map}</div>${inspector}` : map+inspector

  // 尽量复用点击操作，键盘与工具栏保持一致。
  flEvent('keydown',e => {
    if (s.page!==id || e.target.closest('input,textarea,dialog')) return
    const ctrl = e.ctrlKey || e.metaKey
    const action = e.key === 'Escape' && s.flFull ? full : e.key==='Enter' && e.target.hasAttribute('data-fl-node') ? () => selectNode(+e.target.dataset.flNode) : readonly ? null :
      ctrl ? {s:save,z:()=>shift(!e.shiftKey),y:()=>shift(false),c:copy,v:paste}[e.key.toLowerCase()] : e.key==='Delete'?remove:null
    if (action) { e.preventDefault(); action() }
  },true)
  flEvent('dblclick',e => {
    if (readonly || !e.target.closest('.fl-map') || e.target.closest('.fl-input-value')) return
    if (e.target.closest('.fl-node')) configure()
    else go('palette')
  })
  flEvent('wheel',e => {
    if (e.ctrlKey && e.target.closest('.fl-map')) { e.preventDefault(); zoomBy(e.deltaY<0?10:-10) }
  },{passive:false})
  flEvent('pointerdown',e => {
    const map = e.target.closest('.fl-map')
    if (!map || e.button!==0 || e.target.closest('.fl-edge,.fl-input-value')) return
    const firstPin = e.target.closest('[data-fl-pin]')
    if (firstPin && !readonly) {
      const readPin = el => {
        const [node,index,right]=el.dataset.flPin.split(',').map(Number)
        const label = nodes[node][right?'outputs':'inputs'][index]
        return {node,index,right:!!right,label,type:flowPortType(label)}
      }
      const line = document.createElementNS('http://www.w3.org/2000/svg','path')
      const layer = map.querySelector('.fl-pan')
      const point = ev => new DOMPoint(ev.clientX,ev.clientY).matrixTransform(layer.getScreenCTM().inverse())
      const start = point(e)
      line.classList.add('fl-drag')
      layer.append(line)
      map.onpointermove = ev => {
        const to=point(ev)
        line.setAttribute('d','M'+start.x+' '+start.y+' L'+to.x+' '+to.y)
      }
      map.onpointerup = map.onpointercancel = ev => {
        map.onpointermove = null
        line.remove()
        const lastPin = document.elementFromPoint(ev.clientX,ev.clientY)?.closest('[data-fl-pin]')
        if (lastPin && lastPin!==firstPin) connect(readPin(firstPin),readPin(lastPin))
      }
      return
    }
    const card = e.target.closest('.fl-node')
    if (readonly && card) return
    const i = card ? +card.dataset.flNode : null
    const [x,y] = card ? coords[i] : [px,py]
    const scale = (card ? card : map).getScreenCTM().a
    let moved = false, next
    map.onpointermove = ev => {
      const dx=ev.clientX-e.clientX, dy=ev.clientY-e.clientY
      if (!moved && Math.hypot(dx,dy)<4) return
      if (!moved) map.setPointerCapture(e.pointerId)
      moved=true
      next=[x+dx/scale,y+dy/scale]
      if (!card) map.querySelector('.fl-pan').setAttribute('transform',transform(...next))
      else {
        coords[i]=next
        card.setAttribute('transform','translate('+next.join(' ')+')')
        for (const edge of edges) for (const path of map.querySelectorAll('[data-edge="'+edge.i+'"] path')) path.setAttribute('d',lineD(edge))
      }
    }
    map.onpointerup = map.onpointercancel = () => {
      map.onpointermove=null
      if (!moved) return
      if (card) snapshot({positions:{...graph.positions,[i]:next}},{flNode:i,flEdge:null})
      else show({flPan:next})
    }
  })
  return page(`<section class="fl-studio ${s.flFull?'fl-full':''}">${header}${stop}${restore}${next}${controls}${help}${locate}<div class="fl-work">${body}</div>${consoleLine}</section>`)
}
