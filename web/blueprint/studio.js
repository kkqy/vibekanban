import {
  state as S,
  $,
  esc,
  byID,
  actionLink,
  button,
  iconButton,
  toast,
  changed,
  versionLabel,
  blueprintStatus,
  blueprintToggle,
  request,
  post,
  projectPath,
  badge,
  showModal,
  confirmAction,
} from '../ui.js'
import { icon } from '../icons.js'
import {
  boundaries,
  normalize,
  selectionCopy,
  paste,
  removeNodes,
  portAt,
  operationChanges,
  repeatedOperations,
  properties,
  disconnectMissing,
} from './document.js'
import { renderPalette, variableList, showPicker, closePicker } from './palette.js'
import { setupCanvas } from './canvas.js'
import { nodeIcon, stepLabel } from './cards.js'
import { nodeDefinition } from './options.js'
import { configureNode, variableForm, liveForm } from './config.js'
import { inspect, inspectActions } from './inspector.js'
import { setupReplay } from './replay.js'
import { graphChanges, revisionView, versionPanel } from './versions.js'

const drafts = new Map()
const snap = (g) => JSON.stringify(g)

function structure(s) {
  const steps = s.preview ? '版本历史' : s.detail ? '执行步骤' : '节点库'
  const right = s.detail ? '执行详情' : '节点属性'
  const glyph = s.preview ? 'history' : s.detail ? 'activity' : 'layers'
  const back = s.preview ? '返回编辑器' : s.detail ? '返回执行记录' : '返回蓝图列表'
  const backPath = s.preview ? 'blueprint/' + s.bid : s.detail ? 'history' : 'blueprints'
  const tool = (action, name, image, attr = '') =>
    button(
      action,
      `<span>${name}</span>`,
      image,
      'studio-tool',
      `title="${name}" aria-label="${name}" ${attr}`
    )
  const horizontal = S.style === 'c' || S.style === 'd'
  const index = `<div id="node-index" class="${horizontal ? 'studio-index' : 'side-scroll'}" aria-label="定位节点" ${horizontal ? '' : 'hidden'}></div>`
  const panelHead = (name, image, side) => `<div class="side-head">
    <div class="panel-grip"><b>${icon(image, 17)}${name}</b><i class="bp-grip"></i></div>
    ${iconButton('dock', '停靠面板', 'dock')}${iconButton(side, '关闭面板', 'close')}
  </div>`
  return `<div class="studio-bar">
   <a class="studio-back" href="#${esc(backPath)}" aria-label="${back}" title="${back}">${icon('left', 17)}<span>${icon('workflow', 19)}</span></a>
   <div class="graph-title"><div class="row"><h1></h1><span id="enabled"></span><b id="dirty"></b></div><div id="version"></div></div>
   <div id="studio-actions" class="actions wrap"></div>
  </div>
  <div class="studio-tools" role="group" aria-label="蓝图工具">
    ${tool('side', steps, glyph, 'aria-pressed="false" data-panel="0" aria-controls="library"')}
    ${tool('side', '变量', 'cube', 'aria-pressed="false" data-panel="1" aria-controls="library"')}
    ${tool(horizontal ? 'toggle-index' : 'side', '定位节点', 'target', `aria-pressed="${horizontal}" data-panel="2" aria-controls="node-index"`)}
    ${tool('right', right, 'list', 'aria-pressed="false" aria-controls="inspector"')}
    ${s.readonly ? '' : `<a class="studio-tool" href="#history?blueprintId=${esc(s.bid)}" title="执行记录" aria-label="执行记录">${icon('clock', 17)}<span>执行记录</span></a>`}
    <div class="space"></div>
    ${tool('fullscreen', '网页全屏', 'fullscreen', 'aria-pressed="false"')}
  </div>
  ${horizontal ? index : ''}
  <div id="workspace" class="workspace">
    <aside id="library" aria-label="${steps}">
      ${panelHead(steps, glyph, 'left')}
      <div id="${s.preview ? 'versions' : s.detail ? 'timeline' : 'palette'}" class="side-scroll"></div>
      <div id="variables" class="side-scroll stack" hidden></div>
      ${horizontal ? '' : index}
    </aside>
    <section id="viewport" aria-label="蓝图画布">
      <div id="graph"></div><div id="minimap" aria-hidden="true" hidden></div>
      <div class="canvas-top">
        ${
          s.readonly
            ? ''
            : `<div class="edit-tools floating" role="group" aria-label="编辑操作">
          ${iconButton('add', '添加节点', 'plus')}
          ${iconButton('undo', '撤销', 'undo')}${iconButton('redo', '重做', 'redo')}<i></i>
          ${tool('multi', '多选', 'cursor', 'aria-pressed="false"')}
          ${tool('group', '分组', 'layers')}
          ${tool('copy-nodes', '复制', 'copy')}
          ${tool('paste', '粘贴', 'paste')}
          ${tool('delete-nodes', '删除', 'trash')}
        </div>`
        }
        <div id="breadcrumb" class="floating" hidden></div>
      </div>
      <div class="zoom-tools floating" role="group" aria-label="视图控制">
        ${iconButton('zoom-out', '缩小', 'minus')}
        <button data-do="zoom-reset" id="scale" title="恢复原始大小">100%</button>
        ${iconButton('zoom-in', '放大', 'plus')}<i></i>
        ${iconButton('fit', '显示全部节点', 'expand')}
        ${iconButton('minimap', '缩略图', 'grid', 'aria-pressed="false" aria-controls="minimap"')}
        ${iconButton('help', '画布说明', 'info', 'aria-expanded="false" aria-controls="canvas-help"')}
      </div>
      <div id="canvas-help" class="floating" hidden>
        <b>画布操作</b>
        <p>拖动空白处平移，滚轮缩放。点击节点查看详情。</p>
        ${s.readonly ? '' : '<p>双击空白处添加节点，双击节点编辑配置。拖出引脚可连接或添加匹配的节点。</p><p>按住 Shift 拖动框选，按 Delete 删除所选内容。</p>'}
        <div><i class="pin exec"></i> 箭头决定执行顺序</div>
        <div><i class="pin"></i> 彩色引脚传递数据，方形表示数组</div>
        ${button('node-help', '查看节点手册', 'book', 'text-btn', 'aria-haspopup="dialog"')}
      </div>
      <div id="blank-graph" hidden>${icon('workflow', 38)}<h2>${s.readonly ? '没有可显示的节点' : '从一个事件开始'}</h2>
       ${s.readonly ? '' : '<p>打开节点库，或双击空白处添加节点。</p>' + button('add', '添加节点', 'plus', 'btn primary')}</div>
      <div id="issues" hidden></div>
    </section>
    <aside id="inspector" aria-label="${right}">
      ${panelHead(right, 'list', 'right')}
      <div id="inspection" class="side-scroll stack"></div>
    </aside>
  </div>
  ${S.style === 'b' ? '<div id="studio-console"></div>' : ''}`
}

function editTools(s) {
  if (s.readonly) return
  $('.edit-tools [data-do=undo]').disabled = !s.undo.length
  $('.edit-tools [data-do=redo]').disabled = !s.redo.length
  $('.edit-tools [data-do=paste]').disabled = !s.clip
  $('.edit-tools [data-do=copy-nodes]').disabled = !s.ids.length
  $('.edit-tools [data-do=delete-nodes]').disabled = !s.ids.length && s.edge == null
  $('.edit-tools [data-do=group]').disabled = s.ids.length < 2 || !s.ids.every((id) => byID(s.g.nodes, id))
}

function header(s) {
  const h = s.head
  const pending = h.activeVersion !== h.savedVersion
  const title = $('.graph-title h1')
  title.textContent = title.title = h.name
  const summary = $('#studio-console')
  if (summary) {
    const latest = s.detail && s.steps.at(-1)
    summary.innerHTML = icon('terminal', 16) +
      (latest
        ? button('step', esc('#' + latest.id + '  ' + s.layout[latest.nodeId].name + '  ' + stepLabel(s.layout[latest.nodeId].kind, latest)), 'activity', 'text-btn', `data-step="${latest.id}"`)
        : `<span>${s.g.nodes.length} 个节点</span><span>${s.g.edges.length} 条连线</span><span>${s.g.variables.length} 个变量</span>`) +
      (!s.readonly ? button('validate', s.issues.length ? s.issues.length + ' 处问题' : '检查问题', 'check', 'text-btn') : '')
  }
  $('#enabled').innerHTML = s.detail
    ? badge(s.detail.run.status)
    : `<small class="${h.enabled && !h.problem ? 'is-enabled' : ''}">${blueprintStatus(h)}</small>`
  const status = $('#version')
  let problem = !s.readonly && h.problem
  status.classList.toggle('pending', pending)
  if (s.preview) {
    status.textContent = '只读预览 v' + s.version +
      (pending || s.version !== h.activeVersion ? '，' + versionLabel(h) : '')
    $('#studio-actions').innerHTML =
      actionLink('blueprint/' + s.bid, '返回编辑器', 'edit', 'btn compact') +
      (s.version !== h.savedVersion ? button('restore', '恢复为新版本', 'undo', 'btn primary compact') : '')
  } else if (s.detail) {
    const r = s.detail.run
    status.title = '执行 #' + r.id
    status.textContent = (r.finishedAt ? '回放' : '执行') + ' #' + r.id.slice(0, 8) + '，版本 v' + r.version +
      (pending ? '，' + versionLabel(h) : r.version !== h.activeVersion ? '，当前生效 v' + h.activeVersion : '')
    let actions = r.finishedAt ? '' : button('stop', '停止执行', 'stop', 'btn compact red')
    actions += button('stop-chain', '停止整条事件链', 'stop', 'btn compact red')
    if (s.detail.callId) {
      if (r.status === 'failed') actions += '<small>请重新发起操作</small>'
      actions += actionLink('calls/' + s.detail.callId, '查看调用', 'bolt', 'btn compact')
    } else if (r.status === 'failed') {
      // 重试使用当时的版本，依赖可能与当前生效版不同。
      problem = s.g.nodes.map(n => nodeDefinition(n.kind)?.problem).find(Boolean)
      if (!problem) actions +=
        button('retry', '从头执行', 'refresh', 'btn compact', 'data-mode="restart"') +
        button('retry', '从失败处继续', 'play', 'btn compact primary', 'data-mode="resume"')
    }
    if (
      !r.finishedAt &&
      s.detail.unhandledStepIds?.length &&
      s.steps
        .filter((st) => !st.finishedAt)
        .every((st) => st.phase === 'waiting' && !st.requestId && !st.wakeAt)
    )
      actions += button('retry', '重试失败分支', 'refresh', 'btn compact', 'data-mode="branch"')
    $('#studio-actions').innerHTML =
      actions + actionLink('blueprint/' + s.bid, '编辑蓝图', 'edit', 'btn compact')
  } else {
    status.textContent = (pending || s.version !== h.activeVersion ? '正在编辑 v' + s.version + '，' : '') + versionLabel(h)
    $('#dirty').textContent = s.saved !== snap(s.g) ? '未保存' : ''
    $('#studio-actions').innerHTML =
      (h.busy
        ? actionLink('history?blueprintId=' + s.bid, h.activeRuns + ' 次执行中', 'activity', 'text-btn')
        : '') +
      blueprintToggle(h) +
      actionLink('blueprint/' + s.bid + '/' + h.savedVersion, '版本历史', 'history', 'btn compact') +
      button('validate', '检查', 'check', 'btn compact') +
      button('save', '保存蓝图', 'save', 'btn primary compact')
    editTools(s)
  }
  const inside = byID(s.g.composites, s.inside)
  $('#breadcrumb').hidden = !inside
  if (inside)
    $('#breadcrumb').innerHTML =
      button('outside', '返回蓝图', 'layers', 'text-btn') + icon('right', 14) + esc(inside.name)
  const issues = $('#issues')
  const changes = s.readonly ? [] : operationChanges(s.g, s.baseCatalog, s.catalog)
  const repeated = s.readonly ? [] : repeatedOperations(s.g, s.catalog)
  const stale = !s.readonly && h.savedVersion > s.version
  issues.hidden = !s.issues.length && !changes.length && !repeated.length && !stale && !problem
  issues.innerHTML = s.issues
    .map((d) =>
      button(
        'locate',
        esc((s.layout[d.nodeId]?.name || '蓝图') + ' ' + d.message),
        'error',
        'issue',
        `data-id="${esc(d.nodeId)}"`
      )
    )
    .join('')
  if (problem)
    issues.innerHTML += `<div class="row wrap"><small>${esc(problem)}</small>${actionLink('settings/modules', '模块管理', 'blocks', 'text-btn')}</div>`
  if (stale)
    issues.innerHTML += `<div class="row wrap"><small>已有人保存 v${h.savedVersion}，当前仍在编辑 v${s.version}。</small>${button('compare', '对比新版', 'history', 'btn compact')}</div>`
  if (repeated.length)
    issues.innerHTML += `<small>蓝图同时监听和触发「${esc(repeated.join('、'))}」，可能反复触发自身。请检查结束条件。</small>`
  if (changes.length) {
    const labels = [...new Set(changes.map((c) => c.name))]
    const missing = [...new Set(changes.flatMap((c) => c.missing.map((p) => p.name)))]
    issues.innerHTML += `<div class="row wrap"><small>${esc(labels.join('、'))} 的字段已变更，保存蓝图后使用新定义。${missing.length ? '已移除或变更类型的字段有 ' + esc(missing.join('、')) + '。' : ''}</small>
  ${missing.length ? button('disconnect-missing', '移除失效连线和输入', 'close', 'btn compact') : ''}</div>`
  }
}

async function liveState(s) {
  if (s.preview) return
  const path = 'blueprints/' + s.bid
  const active = s.head.activeVersion === s.version
  const shared = s.g.variables.some((v) => v.scope !== 'run' && v.scope !== 'branch')
  const showValues = shared && (!s.detail || (active && !s.detail.run.finishedAt))
  const [live, steps] = await Promise.all([
    showValues ? request(path + '/variables') : [],
    s.detail ? s.detail.canvasSteps : active && s.head.busy ? request(path + '/active-steps?version=' + s.version) : [],
  ])
  s.live = live
  s.steps = steps
}
function reveal(panel, show) {
  const workspace = $('#workspace')
  const open = show ?? !workspace.classList.contains('with-' + panel)
  workspace.classList.toggle('with-' + panel, open)
  if (open && window.innerWidth < 880)
    workspace.classList.remove('with-' + (panel === 'left' ? 'right' : 'left'))
  const panels = document.querySelectorAll('#library > .side-scroll')
  for (const tab of document.querySelectorAll('.studio-tools [data-do=side]')) {
    const current = !panels[tab.dataset.panel].hidden
    tab.setAttribute('aria-pressed', current && workspace.classList.contains('with-left'))
  }
  $('.studio-tools [data-do=right]').setAttribute('aria-pressed', workspace.classList.contains('with-right'))
}

function setSide(panel) {
  const tab = $('.studio-tools [data-panel="' + panel + '"]')
  const open = tab.getAttribute('aria-pressed') !== 'true'
  $('#library').setAttribute('aria-label', tab.title)
  $('#library .panel-grip b').innerHTML = tab.innerHTML
  document.querySelectorAll('#library > .side-scroll').forEach((el, i) => { el.hidden = i !== Number(panel) })
  reveal('left', open)
}

function dock(panel) {
  const docked = panel.classList.toggle('docked')
  const btn = panel.querySelector('[data-do=dock]')
  const label = docked ? '浮动面板' : '停靠面板'
  btn.title = label
  btn.setAttribute('aria-label', label)
  btn.innerHTML = icon(docked ? 'float' : 'dock')
}

function setupPanels(s) {
  const workspace = $('#workspace')
  for (const panel of workspace.querySelectorAll('aside')) {
    panel.querySelector('[data-do=dock]').onclick = () => dock(panel)
    const grip = panel.querySelector('.panel-grip')
    grip.onpointerdown = (e) => {
      if (panel.classList.contains('docked') || window.innerWidth < 880) return
      const x = panel.offsetLeft - e.clientX,
        y = panel.offsetTop - e.clientY
      grip.setPointerCapture(e.pointerId)
      grip.onpointermove = (ev) => {
        panel.style.setProperty('--panel-x', x + ev.clientX + 'px')
        panel.style.setProperty('--panel-y', y + ev.clientY + 'px')
      }
      grip.onlostpointercapture = () => {
        grip.onpointermove = null
      }
    }
  }
  const wide = workspace.clientWidth >= 930
  if (s.preview) {
    if (wide) dock($('#library'))
    reveal('left', true)
  } else if (wide) {
    dock($('#inspector'))
    // 编辑时先展示完整画布，选择节点后再打开属性。执行页保留步骤详情。
    if (s.detail) reveal('right', true)
    if ((S.style === 'b' || S.style === 'e') && workspace.clientWidth >= 1180) {
      dock($('#library'))
      setSide(s.detail ? '0' : '2')
    }
  }
}

function fullscreen() {
  const active = $('#workspace').classList.toggle('fullscreen')
  const el = $('[data-do=fullscreen]')
  const label = active ? '退出网页全屏' : '网页全屏'
  el.title = label
  el.setAttribute('aria-pressed', active)
  el.setAttribute('aria-label', label)
  el.innerHTML = icon(active ? 'shrink' : 'fullscreen', 17) + '<span>' + label + '</span>'
}

async function describe(s, graph) {
  return post(projectPath('ports'), s.readonly ? { graph, catalog: s.catalog } : { graph })
}

async function loadLayout(s) {
  const [layout] = await Promise.all([describe(s, s.g), liveState(s)])
  s.layout = layout
}

export async function openStudio(root, page, id, tab, data) {
  const preview = page === 'blueprint' && !!tab
  const readonly = page === 'run' || preview
  const rev = page === 'run'
    ? await request('blueprints/' + data.run.blueprintId + '?version=' + data.run.version)
    : data
  const draft = !readonly && drafts.get(id)
  const g = normalize(rev.graph)
  const s = {
    id,
    preview,
    readonly,
    bid: rev.blueprint.id,
    head: rev.blueprint,
    version: rev.version,
    g,
    detail: page === 'run' ? data : null,
    baseCatalog: rev.catalog,
    catalog: readonly ? rev.catalog : S.catalog,
    steps: [],
    live: [],
    ids: [],
    issues: [],
    inside: null,
    expandedPins: new Set(),
    undo: [],
    redo: [],
    saved: snap(g),
    matches: (p, k, version) => p === page && k === id && (page === 'run' || version === tab),
    ...(draft || {}),
  }
  root.innerHTML = structure(s)
  setupPanels(s)
  await loadLayout(s)
  if (s.detail) s.replay = setupReplay(s)
  function draw(fit = false, menu = false) {
    if (!byID(s.g.composites, s.inside)) s.inside = null
    s.canvas.draw()
    const index = $('#node-index')
    index.innerHTML = s.g.nodes.map((n, i) => {
      const name = esc(s.layout[n.id]?.name || n.kind)
      const label = `<small>${i + 1}</small>${nodeIcon(n.kind)}<span>${name}</span>`
      return button('locate', label, '', 'visit', `data-id="${esc(n.id)}" aria-pressed="${s.ids.includes(n.id)}" title="${name}"`)
    }).join('') || '<small>暂无节点</small>'
    if (fit) s.canvas.fit(true)
    if (!readonly && menu) renderPalette(s)
    variableList(s)
    header(s)
    inspect(s)
  }
  function selected(ids, edge, visit) {
    s.ids = ids
    s.edge = edge
    for (const entry of $('#node-index').querySelectorAll('button'))
      entry.setAttribute('aria-pressed', ids.includes(entry.dataset.id))
    if (s.detail) {
      s.visit = visit ?? s.view.nodes.get(ids[0])?.steps.at(-1)
      variableList(s)
      s.replay.selected()
    }
    $('#inspection').scrollTop = 0
    if (ids.length || edge != null) {
      if (!s.multi || window.innerWidth >= 880) reveal('right', true)
    } else if (!readonly && !$('#inspector').classList.contains('docked')) reveal('right', false)
    editTools(s)
    inspect(s)
    if (ids.length === 1 && !s.multi) s.canvas.revealNode(ids[0])
  }
  s.added = (id, pos) => {
    if (window.innerWidth < 880) reveal('left', false)
    if (pos) s.canvas.revealNode(id)
    else s.canvas.center(id)
  }
  s.selected = selected
  s.enter = (id) => {
    s.inside = id
    s.ids = []
    s.visit = null
    s.edge = null
    draw(true)
    s.replay?.selected()
  }
  s.focus = (id, visit) => {
    if (!id) return
    const c = s.g.composites.find((c) => c.members.includes(id))
    if (!s.view.nodes.has(id) && s.inside !== c?.id) s.enter(c?.id)
    s.canvas.select([id])
    selected([id], null, visit)
    s.canvas.center(id)
  }
  s.configure = (id) => configureNode(s, id)

  s.change = async (mutator, ids = s.ids, dynamic = true, layout) => {
    if (readonly) return
    const old = snap(s.g)
    try {
      mutator(s.g)
      if (snap(s.g) === old) return
      if (dynamic) s.layout = layout ?? (await describe(s, s.g))
      for (const c of s.g.composites) boundaries(s.g, s.layout, c)
      s.undo.push(old)
      s.redo = []
      s.ids = ids
      s.edge = null
      s.issues = []
      draw(false, dynamic)
    } catch (err) {
      s.g = JSON.parse(old)
      throw err
    }
  }

  s.replaceNode = async (updated) => {
    const id = updated.id,
      old = s.layout[id]
    const next = { ...s.g, nodes: s.g.nodes.map((n) => (n.id === id ? updated : n)) }
    let layout = await describe(s, next)
    if (updated.expand?.length) {
      const valid = updated.expand.filter((x) => {
        const origin = portAt(layout[id], 'out:' + x.port)
        return (
          origin && properties(origin.type).some((f) => JSON.stringify(f.path) === JSON.stringify(x.path))
        )
      })
      if (valid.length !== updated.expand.length) {
        updated.expand = valid
        layout = await describe(s, next)
      }
    }
    const intact = (dir, key) => {
      const prev = portAt(old, dir + ':' + key),
        pin = portAt(layout[id], dir + ':' + key)
      return prev && pin && prev.type === pin.type && prev.kind === pin.kind
    }
    const edges = s.g.edges.filter(
      (e) => (e.from[0] !== id || intact('out', e.from[1])) && (e.to[0] !== id || intact('in', e.to[1]))
    )
    const removed = Object.keys(updated.inputs || {}).filter((key) => !intact('in', key))
    for (const key of removed) delete updated.inputs[key]
    const dropped = s.g.edges.length - edges.length
    // 清理输入或连线可能改变默认规则和旧版会话引脚，只有图仍匹配时才复用布局。
    await s.change(
      (g) => {
        g.nodes = next.nodes
        g.edges = edges
      },
      [id],
      true,
      dropped || removed.length ? undefined : layout
    )
    if (dropped) toast('已断开 ' + dropped + ' 条引脚变更的连线，可撤销')
  }
  async function history(from, to) {
    if (!from.length || readonly) return
    to.push(snap(s.g))
    s.g = JSON.parse(from.pop())
    s.layout = await describe(s, s.g)
    s.issues = []
    s.edge = null
    draw(false, true)
  }

  function showIssues(diagnostics) {
    s.issues = diagnostics || []
    header(s)
    s.canvas.states()
    inspect(s)
    if (s.issues.length) {
      s.focus(s.issues[0].nodeId)
      toast('有 ' + s.issues.length + ' 处需要修改', true)
    }
  }
  async function compareLatest() {
    const latest = await request('blueprints/' + s.bid)
    const base = await revisionView(latest)
    s.head = latest.blueprint
    header(s)
    const dirty = snap(s.g) !== s.saved
    showModal(
      '蓝图已更新至 v' + latest.version,
      `<div class="modal-body">
        <p>${dirty ? '草稿已保留。保存为新版本会采用整份草稿，不会自动合并他人的修改。' : '可以载入最新版本后继续编辑。'}</p>
        <h3>v${latest.version} → ${dirty ? '当前草稿' : 'v' + s.version}</h3>
        ${graphChanges(base, s)}
      </div>
      <footer>${button('close', '返回')}${button('load-latest', '载入新版', 'refresh')}
      ${dirty ? button('publish-draft', '将草稿保存为新版', 'save', 'btn primary') : ''}</footer>`,
      'editor'
    )
    $('#modal [data-do=load-latest]').onclick = () => perform('load-latest', { latest, dirty })
    if (dirty) $('#modal [data-do=publish-draft]').onclick = () => {
      $('#modal').close()
      perform('save', { baseVersion: latest.version })
    }
  }
  async function save({ baseVersion = s.version } = {}) {
    if (readonly && !preview) return
    const submitted = snap(s.g)
    let h
    try {
      h = await post('blueprints/' + s.bid + '/versions', { graph: s.g, baseVersion })
    } catch (err) {
      if (err.status === 409 && !preview) return compareLatest()
      if (err.status !== 422 || err.code !== 'invalid_graph') throw err
      showIssues(err.diagnostics)
      return
    }
    if (preview) {
      location.hash = 'blueprint/' + id + (drafts.has(id) ? '/' + h.savedVersion : '')
    } else {
      s.saved = submitted
      s.baseCatalog = s.catalog
      s.head = h
      s.version = h.savedVersion
      drafts.delete(id)
      showIssues([])
    }
    toast(
      h.savedVersion === h.activeVersion
        ? '蓝图 v' + h.savedVersion + ' 已生效'
        : '已保存 v' + h.savedVersion + '，全部执行结束后自动生效'
    )
    changed(h.projectId)
  }
  const actions = {
    ...inspectActions(s),
    ...s.replay?.actions,
    'show-errors': () => {
      if ($('.studio-tools [data-panel="0"]').getAttribute('aria-pressed') !== 'true') setSide('0')
      s.canvas.adjust()
      return s.replay.actions['step-filter']({ filter: 'errors' })
    },
    left: () => {
      reveal('left', false)
      s.canvas.adjust()
    },
    right: () => {
      reveal('right')
      s.canvas.adjust()
    },
    side: ({ panel }) => {
      setSide(panel)
      s.canvas.adjust()
      if (panel === '0') return s.replay?.selected()
    },
    'toggle-index': () => {
      const index = $('#node-index')
      index.hidden = !index.hidden
      $('[data-do=toggle-index]').setAttribute('aria-pressed', !index.hidden)
    },
    'toggle-pins': ({ id }) => {
      if (s.expandedPins.has(id)) s.expandedPins.delete(id)
      else s.expandedPins.add(id)
      s.canvas.draw()
      s.canvas.revealNode(id)
    },
    fullscreen,
    multi: () => {
      s.multi = !s.multi
      s.canvas.multi(s.multi)
      $('[data-do=multi]').setAttribute('aria-pressed', s.multi)
    },
    minimap: () => {
      s.minimap = !s.minimap
      $('#minimap').hidden = !s.minimap || !s.view.nodes.size
      $('[data-do=minimap]').setAttribute('aria-pressed', s.minimap)
    },
    help: () => {
      const box = $('#canvas-help')
      box.hidden = !box.hidden
      $('[data-do=help]').setAttribute('aria-expanded', !box.hidden)
    },
    'variable-new': () => variableForm(s),
    'variable-config': ({ id }) => variableForm(s, id),
    'variable-live': ({ id }) => liveForm(s, id),
    'variable-add': ({ id }) => showPicker(s, null, null, id),
    'zoom-in': () => s.canvas.graph.zoom(0.12, { maxScale: 2 }),
    'zoom-out': () => s.canvas.graph.zoom(-0.12, { minScale: 0.15 }),
    'zoom-reset': () => s.canvas.graph.zoomTo(1),
    fit: () => s.canvas.fit(),
    add: () => showPicker(s),
    undo: () => history(s.undo, s.redo),
    redo: () => history(s.redo, s.undo),
    'copy-nodes': () => {
      if (!s.ids.length) return
      s.clip = selectionCopy(s.g, s.ids)
      header(s)
      toast('已复制 ' + s.clip.nodes.length + ' 个节点')
    },
    paste: async () => {
      if (!s.clip) return
      const chosen = []
      await s.change((g) => chosen.push(...paste(g, s.clip, s.inside)), chosen)
      s.clip = selectionCopy(s.g, chosen)
      s.canvas.center(chosen[0])
    },
    'delete-nodes': () =>
      s.edge != null
        ? actions.unlink({ edge: s.edge })
        : s.ids.length
          ? s.change((g) => removeNodes(g, s.ids), [])
          : null,
    outside: () => s.enter(null),
    'disconnect-missing': () =>
      s.change((g) => disconnectMissing(g, operationChanges(g, s.baseCatalog, s.catalog))),
    validate: async () => {
      const result = await post(projectPath('validate'), { graph: s.g })
      showIssues(result.diagnostics)
      if (result.valid) toast('蓝图检查通过')
    },
    compare: compareLatest,
    'load-latest': async ({ latest, dirty }) => {
      if (dirty && !(await confirmAction('载入最新版？', '当前未保存的修改将被丢弃。', '丢弃草稿并载入'))) return
      const g = normalize(latest.graph)
      const layout = await describe(s, g)
      Object.assign(s, {
        g, layout, version: latest.version, saved: snap(g), baseCatalog: latest.catalog,
        undo: [], redo: [], ids: [], issues: [], edge: null, inside: null,
      })
      drafts.delete(id)
      $('#modal').close()
      draw(true, true)
      changed(s.head.projectId)
    },
    restore: async () => {
      const baseVersion = s.head.savedVersion
      if (await confirmAction(
        '将 v' + s.version + ' 恢复为新版本？',
        '将使用当前项目的操作和类型检查旧图，并在 v' + baseVersion + ' 之后新增一个版本。原有版本和未保存的草稿都会保留。',
        '恢复为新版本'
      )) await save({ baseVersion })
    },
    save,
  }
  const perform = async (action, attrs) => {
    try {
      await actions[action](attrs)
    } catch (err) {
      toast(err.message, true)
    }
  }
  root.onclick = (e) => {
    const btn = e.target.closest('[data-do]')
    if (btn && actions[btn.dataset.do]) perform(btn.dataset.do, btn.dataset)
  }
  s.key = (e) => {
    if (e.key === 'Escape') {
      if ($('#node-picker')) closePicker()
      else if (!$('#canvas-help').hidden) actions.help()
      else if (s.multi) actions.multi()
      else if ($('#workspace').classList.contains('fullscreen')) fullscreen()
      return true
    }
    if (readonly) return false
    const ctrl = e.ctrlKey || e.metaKey
    const action = ctrl
      ? { s: 'save', z: e.shiftKey ? 'redo' : 'undo', y: 'redo', c: 'copy-nodes', v: 'paste' }[
          e.key.toLowerCase()
        ]
      : ['Backspace', 'Delete'].includes(e.key)
        ? 'delete-nodes'
        : null
    if (!action) return false
    e.preventDefault()
    perform(action)
    return true
  }

  s.canvas = setupCanvas(s)
  s.theme = () => s.canvas.draw()
  s.refreshLogs = (steps) => {
    const output = $('#step-output')
    if (output && steps.has(Number(output.dataset.id))) inspect(s)
  }
  s.refresh = async (extra, step, modulesChanged) => {
    const h = byID(S.blueprints, s.bid)
    const previous = s.head
    if (h) s.head = h
    if (preview) {
      header(s)
      if (modulesChanged) {
        s.canvas.states()
        inspect(s)
      }
      if (previous.savedVersion !== s.head.savedVersion || previous.activeVersion !== s.head.activeVersion)
        await versionPanel(s)
      return
    }
    const finished = s.detail?.run.finishedAt
    if (modulesChanged && !readonly) {
      closePicker()
      s.issues = s.issues.filter(d => d.code !== 'module_unavailable')
      renderPalette(s)
    }
    if (readonly) s.detail = extra
    else if (snap(s.catalog) !== snap(S.catalog)) {
      s.catalog = S.catalog
      await loadLayout(s)
      return draw(false, true)
    }
    await liveState(s)
    header(s)
    s.canvas.states()
    if (readonly && step !== tab) {
      tab = step
      if (step) return s.replay.choose(Number(step))
      s.canvas.select([])
      return selected([])
    }
    if (readonly) {
      // 已结束的步骤不会再更新，概览中的重试记录仍可能增加。
      if (finished && s.visit) return
      s.visit = byID(s.steps, s.visit?.id) || s.visit || s.view.nodes.get(s.ids[0])?.steps.at(-1)
      if (!finished) s.replay.refresh()
    }
    variableList(s)
    if (readonly || s.ids.length) inspect(s)
  }
  s.destroy = () => {
    if (!readonly && s.saved !== snap(s.g))
      drafts.set(id, {
        g: s.g,
        saved: s.saved,
        baseCatalog: s.baseCatalog,
        version: s.version,
        undo: s.undo,
        redo: s.redo,
      })
    else if (!readonly) drafts.delete(id)
    root.onclick = null
    s.canvas.destroy()
  }
  draw(true, true)
  if (preview) await versionPanel(s)
  else if (s.detail) {
    if (tab) await s.replay.choose(Number(tab))
    else await s.replay.selected()
  }
  return s
}
