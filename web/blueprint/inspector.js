import {
  state as S,
  $,
  esc,
  iconButton,
  button,
  actionLink,
  byID,
  option,
  modalForm,
  select,
  request,
  providerName,
  badge,
  statusNames,
  stamp,
  duration,
  toast,
  post,
  changed,
  confirmAction,
} from '../ui.js'
import { markdown, jsonPanel } from '../detail.js'
import { summary, typeName, providerCapabilities } from '../fields.js'
import { requestButton } from '../board.js'
import { eventName } from '../pages.js'
import { connect, keyOf, pair, same, source, portAt, compatible } from './document.js'
import { pinColor } from './canvas.js'
import { ruleForm, boundaryForm, groupForm } from './config.js'
import { icon } from '../icons.js'

function errMsg(d, s) {
  const parts = (d.path || []).map((k) => (typeof k === 'number' ? '第 ' + (k + 1) + ' 项' : k))
  const target = parts.join(' → ') || d.portId
  return `<div class="notice warning">${esc(d.message)}
 ${target ? `<p>${esc(target)}</p>` : ''}${d.expected ? `<p>期望类型为 ${esc(typeName(d.expected, s.catalog))}</p>` : ''}</div>`
}
function title(s, id) {
  return s.view.nodes.get(id)?.name || s.layout[id]?.name || '节点'
}
function pinName(s, [id, key]) {
  return title(s, id) + ' · ' + (portAt(s.view.nodes.get(id), key)?.name || key)
}
function edgePanel(s, edge) {
  return `<h3>${edge.kind === 'exec' ? '执行线' : '数据线'}</h3>
 <div class="definition"><p>${esc(pinName(s, edge.from))}</p>${icon('down', 16)}<p>${esc(pinName(s, edge.to))}</p></div>
 ${s.readonly ? '' : button('unlink', '断开连线', 'close', 'btn compact red', `data-edge="${s.edge}"`)}`
}

function wire(s, node, pin) {
  const candidates = []
  for (const n of s.view.nodes.values()) {
    for (const p of n.ports) {
      if (!compatible(p, pin)) continue
      if (pin.kind === 'data' && node.id === n.id) continue
      if (p.kind === 'exec' && p.direction === 'out' && s.g.edges.some((e) => same(e.from, pair(n.id, p)[0])))
        continue
      if (p.kind === 'data' && p.direction === 'in' && pair(n.id, p).some((t) => source(s.g, t))) continue
      candidates.push({ id: n.id, pin: p, name: pinName(s, [n.id, keyOf(p)]) })
    }
  }
  const options = candidates.map((c, i) => option(i, c.name)).join('')
  if (!candidates.length) {
    toast('没有空闲的匹配引脚，可从画布引脚拖出添加节点。')
    return
  }
  modalForm(
    '连接 · ' + pin.name,
    select('port', pin.direction === 'out' ? '选择目标' : '选择来源', options, 'required'),
    '连接',
    async (data) => {
      await s.change(
        (g) => connect(g, { id: node.id, pin }, candidates[Number(data.get('port'))]),
        [node.id],
        false
      )
    }
  )
}

function pinRow(s, n, p) {
  const side = p.direction === 'in' ? 'to' : 'from'
  const end = [n.id, keyOf(p)]
  const edges = s.view.edges.filter((e) => same(e[side], end))
  const attr = `data-pin="${esc(keyOf(p))}"`
  const input = p.direction === 'in' && p.kind === 'data'
  const one = input || (p.direction === 'out' && p.kind === 'exec')
  const actual = pair(n.id, p)
  const from = edges
    .map((e) => {
      const [id, key] = e[side === 'to' ? 'from' : 'to']
      const i = s.view.edges.indexOf(e)
      return `<div class="row spread"><button class="wire-from" data-do="locate" data-id="${esc(id)}">${side === 'to' ? '来自' : '前往'} ${esc(pinName(s, [id, key]))}</button>${s.readonly ? '' : iconButton('unlink', '断开连线', 'close', `data-edge="${i}"`)}</div>`
    })
    .join('')
  let rule = ''
  if (input) {
    const inherit = n.kind === 'agent.call' && ['mcpIds', 'skillIds'].includes(p.id)
    const brief = p.rule?.optional
      ? inherit
        ? '继承代理配置'
        : '允许省略'
      : summary(p.type, p.rule?.default, s.catalog)
    rule = `<div class="row spread"><span class="pin-value">${edges.length ? '断开后 · ' : ''}${esc(brief)}</span>
 ${s.readonly ? '' : button('rule', '设置', '', 'text-btn', attr)}</div>`
  }
  const linkedElsewhere = !from && s.inside && input && source(s.g, actual[0])
  const meta = n.kind === 'mcp.call' && input ? n.config.inputSchema?.properties?.[p.id] : null
  return `<div class="pin-row">
 <div class="row"><span class="pin ${p.kind}" style="--pin:${pinColor(p)}"></span><b>${esc(p.name)}</b>
 <small>${p.kind === 'exec' ? '执行线' : esc(typeName(p.type, s.catalog))}</small><div class="space"></div>
 ${!s.readonly && !(one && edges.length) ? iconButton('link', '连接' + p.name, 'network', attr) : ''}</div>
 ${p.targets ? `<small>${esc(p.targets.map((t) => title(s, t[0])).join('、'))}</small>` : ''}
 ${meta ? `<small>${n.config.inputSchema.required?.includes(p.id) ? '必填 · ' : ''}${esc(meta.description || meta.type || 'JSON 文本')}</small>` : ''}
 ${from}${linkedElsewhere ? `<small>来自组合外 · ${esc(title(s, linkedElsewhere[0]))}</small>` : ''}${rule}</div>`
}

function ports(s, n) {
  return ['in', 'out']
    .map((dir) => {
      const pins = n.ports.filter((p) => p.direction === dir)
      return pins.length
        ? `<div class="port-list"><h4>${dir === 'in' ? '输入' : '输出'}</h4>${pins.map((p) => pinRow(s, n, p)).join('')}</div>`
        : ''
    })
    .join('')
}
function groupControls(s) {
  return `<h3>已选 ${s.ids.length} 项</h3>
 ${button('copy-nodes', '复制选中节点', 'copy', 'btn compact')}
 ${s.ids.every((id) => byID(s.g.nodes, id)) ? button('group', '新建分组', 'layers', 'btn compact') + (!s.inside ? button('fold', '折叠为组合', 'blocks', 'btn compact') : '') : ''}
 ${button('delete-nodes', '删除所选节点', 'trash', 'btn compact red')}`
}

function editorCapabilities(s, n) {
  const wire = source(s.g, [n.id, 'agent'])
  const origin = wire && byID(s.g.nodes, wire[0])
  let v = wire ? null : portAt(n, 'in:agent')?.rule?.default
  if (origin?.kind === 'constant') v = origin.config.value
  if (origin?.kind === 'agent.default') v = { resolve: 'projectAgent' }
  if (origin?.kind === 'agent.profile') v = { resolve: 'profile', profileId: origin.config.profileId }
  if (origin?.kind === 'variable.get')
    v = s.live.find((r) => r.variableId === origin.config.variableId)?.value
  if (v?.resolve)
    v = byID(S.profiles, v.resolve === 'profile' ? v.profileId : S.project.defaultProfileId)?.value
  if (!wire && !v) return '<small>请在代理输入上选择代理，或设置项目默认代理。</small>'
  return providerCapabilities(byID(S.providers, v?.provider))
}

export function inspect(s) {
  const host = $('#inspection')
  const offset = host.scrollTop
  const [id] = s.ids,
    n = s.view.nodes.get(id)
  const group = byID(s.g.groups, id)
  let html = ''
  if (s.edge != null && s.view.edges[s.edge]) html = edgePanel(s, s.view.edges[s.edge])
  else if (s.ids.length > 1) html = groupControls(s)
  else if (group)
    html = `<h3>${esc(group.name)}</h3><p>${group.members.length} 个节点</p>${s.readonly ? '' : button('ungroup', '取消分组', 'layers', 'btn compact')}`
  else if (n) {
    const composite = n.kind === 'composite'
    const editable = !s.readonly
    html = `<div class="row"><h3>${esc(n.name)}</h3><div class="space"></div>
 ${editable ? iconButton('copy-nodes', '复制节点', 'copy') + iconButton('delete-nodes', '删除节点', 'trash') : ''}</div>
 ${composite ? button('enter', '进入组合', 'right', 'btn compact') + (editable ? button('boundary', '管理外部引脚', 'network', 'btn compact') + button('unfold', '在原位置展开', 'layers', 'btn compact') : '') : ''}
 ${!composite && editable ? button('configure', '配置节点', 'settings', 'btn compact') : ''}
 ${n.kind === 'constant' ? jsonPanel('常量值', n.config.value, true) : ''}
 ${n.kind === 'agent.call' && !s.readonly ? '<small>可在配置中编辑提示词模板、具名输入和输出。</small>' + editorCapabilities(s, n) : ''}
 ${s.issues
   .filter((d) => d.nodeId === id)
   .map((d) => errMsg(d, s))
   .join('')}`
    if (!s.readonly) {
      const current = s.steps.filter((st) => (n.members || [id]).includes(st.nodeId))
      html +=
        current
          .map((st) =>
            actionLink('run/' + st.runId + '/' + st.id, '查看执行步骤 #' + st.id, 'activity', 'text-btn')
          )
          .join('') + ports(s, n)
    } else {
      const steps = s.steps.filter((st) => (n.members || [id]).includes(st.nodeId) || st.error?.nodeId === id)
      html += s.detail.joinCounts[id] ? joinCounts(s.detail.joinCounts[id]) : ''
      if (steps.length) {
        const selected = steps.find((st) => st.id === s.stepId) || steps.at(-1)
        html +=
          select(
            'visit',
            '选择到达记录',
            steps
              .map((st) =>
                option(
                  st.id,
                  '步骤 ' + st.id + ' · 分支 ' + st.branchId.slice(0, 5) + ' · ' + statusNames[st.phase],
                  selected.id
                )
              )
              .join('')
          ) + `<div class="stack" id="step-output" data-id="${selected.id}"></div>`
      } else
        html += `<p class="hint">${['function', 'variable', 'constant'].includes(n.category) ? '在读取它的动作步骤中查看本次取值。' : '本次执行还未到达这里。'}</p>`
      html += `<details class="values"><summary>查看节点配置</summary>${ports(s, n)}${n.config ? jsonPanel('配置详情', n.config) : ''}</details>`
    }
  } else if (s.readonly) html = overview(s)
  else
    html = `<h3>节点属性</h3><p class="hint">选择节点查看输入和输出。双击节点编辑配置，从引脚拖到空白处添加匹配的节点。</p>
 <div class="helper"><p><kbd>Shift</kbd> + 拖动可框选</p><p>拖动空白处平移，滚轮缩放</p>
 <p>执行线 ${icon('play', 14)} 决定先后</p><p>数据线 <i class="pin"></i> 传递取值</p></div>
 ${s.g.nodes.length ? select('locate', '定位节点', option('', '选择节点') + s.g.nodes.map((n) => option(n.id, title(s, n.id))).join('')) : ''}
 ${actionLink('operations', '管理操作', 'bolt', 'text-btn')}${actionLink('types', '管理类型', 'blocks', 'text-btn')}
 ${s.head.busy ? actionLink('history?blueprintId=' + s.bid, '查看正在运行的执行', 'activity', 'text-btn') : ''}`
  const open = [...host.querySelectorAll('details[open] summary')].map((el) => el.textContent)
  host.innerHTML = html
  for (const el of host.querySelectorAll('details'))
    if (open.includes(el.querySelector('summary')?.textContent)) el.open = true
  host.scrollTop = offset
  if ($('#step-output')) stepDetails(s, $('#step-output'), offset, open)
  const locate = host.querySelector('[name=locate]')
  if (locate)
    locate.onchange = () => {
      if (locate.value) s.focus(locate.value)
    }
  const visit = host.querySelector('[name=visit]')
  if (visit) visit.onchange = () => s.chooseStep(Number(visit.value))
}

function joinCounts(counts) {
  return `<div class="notice">汇合输入计数 · ${Object.values(counts)
    .map((v, i) => i + 1 + ' 路 ' + v + ' 次')
    .join('，')}</div>`
}

function overview(s) {
  const { run: r, event: e, retryIds, childEventIds, branches, joinCounts: counts } = s.detail
  const positions = branches.filter((b) => ['ready', 'evaluating', 'calling', 'waiting'].includes(b.phase))
  const labels = { input: '待输入', choice: '待选择', join: '待汇合', agent: '排队中' }
  const tasks = r.taskIds.filter((id) => S.cards.some((c) => c.task.id === id))
  return `<h3>本次执行</h3><div class="row spread">${badge(r.status)}
 <time ${r.finishedAt ? '' : `data-start="${r.createdAt}"`}>${duration(r.createdAt, r.finishedAt)}</time></div>
 ${actionLink('event/' + e.id, eventName(e), 'bolt', 'btn compact')}
 ${e.parentRunId ? actionLink('run/' + e.parentRunId + '/' + e.parentStepId, '查看上游步骤', 'network', 'text-btn') : ''}
 ${tasks.map((id) => actionLink('task/' + id, '任务 #' + id, 'file', 'text-btn')).join('')}
 ${positions.length ? `<h4>当前分支</h4>${positions.map((b) => button('step', esc(b.id.slice(0, 5) + ' · ' + title(s, b.nodeId) + ' · ' + (labels[b.waitingFor] || statusNames[b.phase])), 'right', 'text-btn', `data-step="${b.stepId}"`)).join('')}` : ''}
 ${Object.entries(counts)
   .map(([id, c]) => '<small>' + esc(title(s, id)) + '</small>' + joinCounts(c))
   .join('')}
 ${s.steps
   .filter((st) => st.requestId && st.phase === 'waiting')
   .map((st) => requestButton(st.requestId, '回答 · ' + title(s, st.nodeId)))
   .join('')}
 ${s.steps
   .filter((st) => st.error)
   .map((st) => button('step', esc(st.error.message), 'error', 'issue', `data-step="${st.id}"`))
   .join('')}
 ${r.retryOf ? actionLink('run/' + r.retryOf, '查看原始执行', 'history', 'text-btn') : ''}
 ${retryIds.map((id, i) => actionLink('run/' + id, '重试 ' + (i + 1), 'refresh', 'text-btn')).join('')}
 ${childEventIds.length ? `<h4>下游事件</h4>${childEventIds.map((id, i) => actionLink('event/' + id, '触发 ' + (i + 1), 'bolt', 'text-btn')).join('')}` : ''}
 <p class="hint">选择步骤查看输入、输出和日志。点击空白处回到执行概览。</p>`
}

function callInfo(call) {
  if (!call) return ''
  const { requested: r, reported } = call
  if (!r?.agent) return jsonPanel('工具调用', call)
  const mode = { project: '跟随项目', profile: '指定配置', wire: '来自连线', literal: '自定义代理' }
  return `<dl class="report">
 <dt>本次代理</dt><dd>${esc(providerName(r.agent.provider))}</dd>
 <dt>来源</dt><dd>${esc([mode[r.source], r.profileName || r.sourceNode].filter(Boolean).join(' · '))}</dd>
 <dt>请求模型</dt><dd>${esc(r.effectiveModel || '代理默认')}</dd>
 <dt>报告模型</dt><dd>${esc(reported?.model || '未提供')}</dd>
 <dt>用量</dt><dd>${
   reported?.usage
     ? esc(
         Object.entries(reported.usage)
           .map(([k, v]) => k + ' ' + v)
           .join('，')
       )
     : '未提供'
 }</dd></dl>${r.prompt ? `<details class="values"><summary>本次提示词</summary><pre class="path">${esc(r.prompt)}</pre></details>` : ''}${providerCapabilities(byID(S.providers, r.agent.provider))}${jsonPanel('调用选项与扩展', call)}`
}
async function stepDetails(s, holder, offset, open) {
  try {
    const d = await request('runs/' + s.id + '/steps/' + holder.dataset.id)
    if (!holder.isConnected) return
    const { step, inputs, outputs, logs, call, functions } = d
    const raw = outputs?.raw
    const text = logs
      .filter((l) => l.kind === 'display')
      .map((l) => l.message)
      .join('\n')
    const progress = logs.filter((l) => l.kind !== 'display')
    holder.innerHTML = `<div class="row spread">${badge(step.phase)}<time ${step.finishedAt ? '' : `data-start="${step.startedAt || step.createdAt}"`}>${duration(step.startedAt || step.createdAt, step.finishedAt)}</time></div>
 ${step.error ? errMsg(step.error, s) : ''}
 ${step.requestId && step.phase === 'waiting' ? requestButton(step.requestId, '回答请求') : ''}
 ${text ? markdown(text) : ''}${raw ? `<details class="values" open><summary>原始回复</summary><pre class="path">${esc(raw)}</pre></details>` : ''}
 ${callInfo(call)}${jsonPanel('本次输入', inputs)}${jsonPanel('本次输出', outputs)}
 ${functions?.length || Object.keys(functions || {}).length ? jsonPanel('同步函数取值', functions) : ''}
 ${progress.length ? `<div class="step-logs"><h4>运行日志</h4>${progress.map((l) => `<div><time>${stamp(l.createdAt)}</time><p>${esc(l.message)}</p></div>`).join('')}</div>` : ''}
 ${actionLink('event/' + s.detail.event.id, '查看触发事件', 'bolt', 'text-btn')}`
    for (const el of holder.querySelectorAll('details'))
      if (open.includes(el.querySelector('summary')?.textContent)) el.open = true
    $('#inspection').scrollTop = offset
  } catch (err) {
    if (holder.isConnected) holder.textContent = err.message
  }
}

export function timeline(s) {
  const host = $('#timeline')
  const scroll = host.scrollTop
  host.innerHTML = `<div class="row spread"><b>执行步骤</b><small>${s.steps.length} 次到达</small></div>
 ${s.steps
   .map(
     (
       st
     ) => `<button class="visit ${st.phase}" data-do="step" data-step="${st.id}" aria-pressed="${s.stepId === st.id}">
 <span class="dot"></span><span>${esc(title(s, st.nodeId))}<small>#${st.id} · ${st.branchId.slice(0, 5)} · ${st.phase === 'waiting' && !st.requestId ? '待汇合' : statusNames[st.phase]}</small></span></button>`
   )
   .join('')}`
  host.scrollTop = scroll
}
export function inspectActions(s) {
  const node = () => s.view.nodes.get(s.ids[0])
  const ungroup = (kind) =>
    s.change(
      (g) => {
        g[kind] = g[kind].filter((c) => c.id !== s.ids[0])
      },
      [],
      false
    )
  return {
    configure: () => s.configure(s.ids[0]),
    rule: ({ pin }) => ruleForm(s, s.ids[0], portAt(node(), pin)),
    link: ({ pin }) => wire(s, node(), portAt(node(), pin)),
    unlink: ({ edge }) =>
      s.change(
        (g) => {
          const list = s.view.edges[Number(edge)].indices
          g.edges = g.edges.filter((_, i) => !list.includes(i))
        },
        s.ids,
        false
      ),
    locate: ({ id }) => s.focus(id),
    step: ({ step }) => s.chooseStep(Number(step)),
    group: () => groupForm(s, false),
    fold: () => groupForm(s, true),
    ungroup: () => ungroup('groups'),
    unfold: () => ungroup('composites'),
    enter: () => s.enter(s.ids[0]),
    boundary: () => boundaryForm(s, s.ids[0]),
    stop: async () => {
      if (
        !(await confirmAction(
          '停止本次执行？',
          '所有分支和未回答请求将结束，已经产生的修改会保留。',
          '停止执行'
        ))
      )
        return
      await post('runs/' + s.id + '/stop', {})
      changed()
    },
    retry: async ({ mode }) => {
      const r = await post('runs/' + s.id + '/retry', { mode })
      location.hash = 'run/' + r.id
      changed()
    },
  }
}
