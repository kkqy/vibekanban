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
  request,
  post,
  projectPath,
  badge,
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
  disconnectMissing,
} from './document.js'
import { renderPalette, variableList, showPicker, closePicker } from './palette.js'
import { setupCanvas } from './canvas.js'
import { configureNode, variableForm, liveForm } from './config.js'
import { inspect, inspectActions, timeline } from './inspector.js'

const drafts = new Map()
const snap = (g) => JSON.stringify(g)

function structure(s) {
  const tabs = s.readonly ? ['步骤', '变量'] : ['节点', '变量']
  return `<div class="studio-bar">
 ${actionLink(s.readonly ? 'history' : 'blueprints', s.readonly ? '执行记录' : '蓝图', 'list', 'btn compact')}
 <div class="graph-title"><div class="row"><h1></h1><span id="enabled"></span><b id="dirty"></b></div><div id="version"></div></div>
 <span class="space"></span><div id="studio-actions" class="actions wrap"></div>
 </div>
 <div id="workspace" class="workspace">
 <aside id="library" aria-label="${s.readonly ? '步骤和变量' : '节点和变量'}">
 <div class="tabs">${tabs.map((name, i) => button('side', name, '', '', `aria-pressed="${!i}" data-panel="${i}"`)).join('')}${iconButton('left', '收起侧栏', 'close')}</div>
 <div id="${s.readonly ? 'timeline' : 'palette'}" class="side-scroll"></div><div id="variables" class="side-scroll stack" hidden></div></aside>
 <section id="viewport" aria-label="蓝图画布">
 <div id="graph"></div><div id="minimap" aria-hidden="true"></div>
 <div class="zoom-tools floating">
 ${iconButton('left', s.readonly ? '查看步骤' : '节点库', 'layers')}
 ${s.readonly ? '' : iconButton('add', '添加节点', 'plus') + iconButton('undo', '撤销', 'history') + iconButton('redo', '重做', 'refresh') + iconButton('paste', '粘贴', 'copy')}
 <button data-do="zoom-out" class="icon-btn" aria-label="缩小">−</button>
 <button data-do="zoom-reset" id="scale" title="恢复原始大小">100%</button>
 <button data-do="zoom-in" class="icon-btn" aria-label="放大">＋</button>
 ${iconButton('fit', '显示全部节点', 'board')}${iconButton('right', s.readonly ? '执行详情' : '节点属性', 'settings')}
 </div>
 <div id="breadcrumb" class="floating" hidden></div>
 <div id="blank-graph" hidden>${icon('network', 38)}<h2>${s.readonly ? '没有可显示的节点' : '从一个事件开始'}</h2>
 ${s.readonly ? '' : '<p>从左侧选择节点，或双击空白处添加。</p>' + button('add', '添加节点', 'plus', 'btn primary')}</div>
 <div id="issues" class="floating" hidden></div>
 </section>
 <aside id="inspector" aria-label="${s.readonly ? '执行详情' : '节点属性'}">
 <div class="row spread side-head"><b>${s.readonly ? '执行详情' : '属性'}</b>${iconButton('right', '收起属性', 'close')}</div>
 <div id="inspection" class="side-scroll stack"></div></aside>
 </div>`
}

function header(s) {
  const h = s.head
  const pending = h.activeVersion !== h.savedVersion
  $('.graph-title h1').textContent = h.name
  $('#enabled').innerHTML = s.readonly
    ? badge(s.detail.run.status)
    : `<small>${h.enabled ? '已启用' : '已停用'}</small>`
  const status = $('#version')
  status.classList.toggle('pending', pending)
  if (s.readonly) {
    const r = s.detail.run
    status.textContent = r.finishedAt
      ? '历史执行 v' + r.version + ' · ' + (pending ? versionLabel(h) : '当前生效 v' + h.activeVersion)
      : '正在查看运行版 v' +
        r.version +
        (pending ? ' · 已保存 v' + h.savedVersion + ' · 全部节点退出后自动切换' : '')
    let actions = r.finishedAt ? '' : button('stop', '停止执行', 'stop', 'btn compact red')
    if (r.status === 'failed')
      actions +=
        button('retry', '从头执行', 'refresh', 'btn compact', 'data-mode="restart"') +
        button('retry', '从失败处继续', 'play', 'btn compact primary', 'data-mode="resume"')
    if (
      !r.finishedAt &&
      s.detail.unhandledStepIds?.length &&
      s.steps.filter((st) => !st.finishedAt).every((st) => st.phase === 'waiting' && !st.requestId)
    )
      actions += button('retry', '重试失败分支', 'refresh', 'btn compact', 'data-mode="branch"')
    $('#studio-actions').innerHTML =
      actions + actionLink('blueprint/' + s.bid, '编辑蓝图', 'edit', 'btn compact')
  } else {
    const prefix = '正在编辑 v' + s.version + ' · '
    status.textContent =
      prefix +
      (pending
        ? '当前运行 v' +
          h.activeVersion +
          ' · 新触发仍使用 v' +
          h.activeVersion +
          ' · 已保存 v' +
          h.savedVersion +
          '，空闲后生效'
        : versionLabel(h))
    $('#dirty').textContent = s.saved !== snap(s.g) ? '未保存' : ''
    $('#studio-actions').innerHTML =
      (h.busy
        ? actionLink('history?blueprintId=' + s.bid, h.activeRuns + ' 次执行中', 'activity', 'text-btn')
        : '') +
      button(
        'toggle',
        h.enabled ? '停用' : '启用',
        h.enabled ? 'pause' : 'play',
        'btn compact',
        `data-id="${h.id}"`
      ) +
      button('validate', '检查', 'check', 'btn compact') +
      button('save', '保存蓝图', 'check', 'btn primary compact')
    $('[data-do=undo]').disabled = !s.undo.length
    $('[data-do=redo]').disabled = !s.redo.length
    $('[data-do=paste]').disabled = !s.clip
  }
  const inside = byID(s.g.composites, s.inside)
  $('#breadcrumb').hidden = !inside
  if (inside)
    $('#breadcrumb').innerHTML =
      button('outside', '返回蓝图', 'layers', 'text-btn') + icon('right', 14) + esc(inside.name)
  const issues = $('#issues')
  const changes = s.readonly ? [] : operationChanges(s.g, s.baseCatalog, s.catalog)
  issues.hidden = !s.issues.length && !changes.length
  issues.innerHTML = s.issues
    .map((d) =>
      button(
        'locate',
        esc((s.layout[d.nodeId]?.name || '蓝图') + ' · ' + d.message),
        'error',
        'issue',
        `data-id="${esc(d.nodeId)}"`
      )
    )
    .join('')
  if (changes.length) {
    const labels = [...new Set(changes.map((c) => c.name))]
    const missing = [...new Set(changes.flatMap((c) => c.missing.map((p) => p.name)))]
    issues.innerHTML += `<div class="row wrap"><small>${esc(labels.join('、'))} 的参数已变更，保存蓝图后使用新定义。${missing.length ? '已移除或变更类型的参数有 ' + esc(missing.join('、')) + '。' : ''}</small>
  ${missing.length ? button('disconnect-missing', '移除失效连线和输入', 'close', 'btn compact') : ''}</div>`
  }
}

async function liveState(s) {
  const live = request('blueprints/' + s.bid + '/variables')
  if (s.readonly) s.steps = s.detail.steps
  else {
    s.steps = []
    if (s.head.busy && s.head.activeVersion === s.version) {
      const path = 'runs?projectId=' + S.project.id + '&blueprintId=' + s.bid + '&status='
      const sets = await Promise.all(['queued', 'running', 'waiting'].map((status) => request(path + status)))
      const runs = await Promise.all(sets.flatMap((group) => group.items.map((r) => request('runs/' + r.id))))
      s.steps = runs.flatMap((d) =>
        d.steps.filter((st) => !st.finishedAt).map((st) => ({ ...st, runId: d.run.id }))
      )
    }
  }
  s.live = await live
  if (s.readonly && (s.version !== s.head.activeVersion || s.detail.run.finishedAt)) s.live = []
}
function setSide(s, index) {
  const library = $('#library')
  const tabs = library.querySelectorAll('[data-do=side]')
  tabs.forEach((el, i) => el.setAttribute('aria-pressed', Number(index) === i))
  library.querySelector('.side-scroll').hidden = Number(index) !== 0
  $('#variables').hidden = Number(index) !== 1
}
function reveal(panel, show) {
  const el = $('#workspace')
  if (show == null) el.classList.toggle('with-' + panel)
  else el.classList.toggle('with-' + panel, show)
  if (el.classList.contains('with-' + panel) && window.innerWidth < 880)
    el.classList.remove('with-' + (panel === 'left' ? 'right' : 'left'))
}

async function describe(s, graph) {
  return post(projectPath('ports'), s.readonly ? { graph, catalog: s.catalog } : { graph })
}

export async function openStudio(root, page, id, tab, data) {
  const readonly = page === 'run'
  const rev = readonly
    ? await request('blueprints/' + data.run.blueprintId + '?version=' + data.run.version)
    : data
  const draft = !readonly && drafts.get(id)
  const g = normalize(rev.graph)
  const s = {
    id,
    readonly,
    bid: rev.blueprint.id,
    head: rev.blueprint,
    version: rev.version,
    g,
    detail: readonly ? data : null,
    baseCatalog: rev.catalog,
    catalog: readonly ? rev.catalog : S.catalog,
    steps: [],
    ids: [],
    issues: [],
    inside: null,
    undo: [],
    redo: [],
    saved: snap(g),
    matches: (p, k) => p === page && k === id,
    ...(draft || {}),
  }
  root.innerHTML = structure(s)
  if (window.innerWidth >= 880) reveal('right', true)
  if (window.innerWidth >= 1080) reveal('left', true)
  const [layout] = await Promise.all([describe(s, s.g), liveState(s)])
  s.layout = layout
  function draw(fit = false, menu = false) {
    if (!byID(s.g.composites, s.inside)) s.inside = null
    s.canvas.draw()
    if (fit) s.canvas.fit(true)
    if (!readonly && menu) renderPalette(s)
    if (readonly) timeline(s)
    variableList(s)
    header(s)
    inspect(s)
  }
  function selected(ids, edge) {
    s.ids = ids
    s.edge = edge
    if (readonly) {
      const node = s.view.nodes.get(ids[0])
      const latest = s.steps.findLast((st) => (node?.members || ids).includes(st.nodeId))
      s.stepId = latest?.id
      timeline(s)
    }
    $('#inspection').scrollTop = 0
    if (ids.length || edge != null) reveal('right', true)
    inspect(s)
  }
  s.selected = selected
  s.enter = (id) => {
    s.inside = id
    s.ids = []
    s.stepId = null
    s.edge = null
    draw(true)
  }
  s.focus = (id) => {
    if (!id) return
    const c = s.g.composites.find((c) => c.members.includes(id))
    if (!s.view.nodes.has(id) && s.inside !== c?.id) s.enter(c?.id)
    s.canvas.select([id])
    selected([id])
    s.canvas.center(id)
  }
  s.chooseStep = (step) => {
    const st = byID(s.steps, step)
    if (!st) return
    s.focus(st.nodeId)
    s.stepId = step
    timeline(s)
    inspect(s)
  }
  s.configure = (id) => configureNode(s, id)

  async function commit(old, ids, dynamic) {
    if (snap(s.g) === old) return
    s.undo.push(old)
    s.redo = []
    if (dynamic) s.layout = await describe(s, s.g)
    for (const c of s.g.composites) boundaries(s.g, s.layout, c)
    s.ids = ids
    s.edge = null
    s.issues = []
    draw(false, dynamic)
  }
  s.change = async (mutator, ids = s.ids, dynamic = true) => {
    if (readonly) return
    const old = snap(s.g)
    try {
      mutator(s.g)
      await commit(old, ids, dynamic)
    } catch (err) {
      s.g = JSON.parse(old)
      throw err
    }
  }

  s.replaceNode = async (updated) => {
    const id = updated.id,
      old = s.layout[id]
    const next = { ...s.g, nodes: s.g.nodes.map((n) => (n.id === id ? updated : n)) }
    const layout = await describe(s, next)
    const intact = (dir, key) => {
      const prev = portAt(old, dir + ':' + key),
        pin = portAt(layout[id], dir + ':' + key)
      return prev && pin && prev.type === pin.type && prev.kind === pin.kind
    }
    const edges = s.g.edges.filter(
      (e) => (e.from[0] !== id || intact('out', e.from[1])) && (e.to[0] !== id || intact('in', e.to[1]))
    )
    for (const key in updated.inputs) if (!intact('in', key)) delete updated.inputs[key]
    const dropped = s.g.edges.length - edges.length
    await s.change(
      (g) => {
        g.nodes = next.nodes
        g.edges = edges
      },
      [id]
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

  async function validate() {
    const d = await post(projectPath('validate'), { graph: s.g })
    s.issues = d.diagnostics || []
    header(s)
    s.canvas.states()
    inspect(s)
    if (!d.valid) {
      s.focus(s.issues[0]?.nodeId)
      toast('有 ' + s.issues.length + ' 处需要修改', true)
    }
    return d.valid
  }
  async function save() {
    if (readonly) return
    if (!(await validate())) return
    const submitted = snap(s.g)
    const h = await post('blueprints/' + s.bid + '/versions', { graph: JSON.parse(submitted) })
    s.saved = submitted
    s.baseCatalog = s.catalog
    s.head = h
    s.version = h.savedVersion
    drafts.delete(id)
    header(s)
    toast(
      h.savedVersion === h.activeVersion
        ? '蓝图 v' + h.savedVersion + ' 已生效'
        : '已保存 v' + h.savedVersion + '，全部执行结束后自动生效'
    )
    changed()
  }
  const actions = {
    ...inspectActions(s),
    left: () => reveal('left'),
    right: () => reveal('right'),
    side: ({ panel }) => setSide(s, panel),
    'variable-new': () => variableForm(s),
    'variable-config': ({ id }) => variableForm(s, id),
    'variable-live': ({ id }) => liveForm(s, id),
    'variable-add': ({ id }) => showPicker(s, s.canvas.middle(), null, id),
    'zoom-in': () => s.canvas.graph.zoom(0.12, { maxScale: 2 }),
    'zoom-out': () => s.canvas.graph.zoom(-0.12, { minScale: 0.15 }),
    'zoom-reset': () => s.canvas.graph.zoomTo(1),
    fit: () => s.canvas.fit(),
    add: () => showPicker(s, s.canvas.middle()),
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
      if (await validate()) toast('蓝图检查通过')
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
      closePicker()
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
  s.refresh = async (extra, step) => {
    const h = byID(S.blueprints, s.bid)
    if (h) s.head = h
    if (readonly) s.detail = extra
    else if (snap(s.catalog) !== snap(S.catalog)) {
      s.catalog = S.catalog
      s.layout = await describe(s, s.g)
      draw(false, true)
    }
    await liveState(s)
    header(s)
    variableList(s)
    s.canvas.states()
    if (!readonly && s.ids.length) inspect(s)
    if (readonly) {
      timeline(s)
      if (step !== tab) {
        tab = step
        s.chooseStep(Number(step))
      }
      inspect(s)
    }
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
  if (readonly && tab) s.chooseStep(Number(tab))
  return s
}
