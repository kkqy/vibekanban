import {
  state as S,
  $,
  esc,
  jsonPanel,
  iconButton,
  button,
  actionLink,
  byID,
  option,
  modalForm,
  check,
  uid,
  select,
  request,
  providerName,
  badge,
  statusNames,
  stamp,
  duration,
  callDuration,
  toast,
  post,
  changed,
  navigateOrRefresh,
  confirmAction,
} from '../ui.js'
import { markdown, comparison, commandOutput } from '../output.js'
import { typeName, providerCapabilities, wiredOnly } from '../fields.js'
import { requestButton } from '../board.js'
import { eventName } from '../pages.js'
import { connect, keyOf, pair, same, source, portAt, compatible, properties } from './document.js'
import { pinColor, stepLabel, defaultText, inputFallback } from './cards.js'
import { nodeDefinition } from './options.js'
import { callAgent, ruleForm, boundaryForm, groupForm } from './config.js'
import { modelSummary } from '../model-options.js'
import { icon } from '../icons.js'

function errMsg(d, s) {
  const parts = (d.path || []).map((k) => (typeof k === 'number' ? '第 ' + (k + 1) + ' 项' : k))
  const node = s.layout[d.nodeId]
  const target = parts.join(' → ') || byID(node?.ports, d.portId)?.name || d.portId
  const origin = s.detail && node && d.nodeId !== s.ids[0]
    ? button('error-source', '定位来源 · ' + esc(node.name), 'target', 'text-btn')
    : ''
  return `<div class="notice warning">${esc(d.message)}
 ${target ? `<p>${esc(target)}</p>` : ''}${d.expected ? `<p>期望类型为 ${esc(typeName(d.expected, s.catalog))}</p>` : ''}${origin}</div>`
}
function title(s, id) {
  return s.view.nodes.get(id)?.name || s.layout[id]?.name || '节点'
}
function pinName(s, [id, key]) {
  return title(s, id) + '的' + (portAt(s.view.nodes.get(id), key)?.name || key)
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
    '连接 ' + pin.name,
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
  const linkedElsewhere = !from && s.inside && input && source(s.g, actual[0])
  let rule = ''
  if (input) {
    const needsWire = wiredOnly(p.type, s.catalog)
    const fallback = inputFallback(n, p, s.layout)
    let brief = p.required ? '运行时需要值' : '可省略'
    if (p.rule?.default !== undefined) {
      const when = from || linkedElsewhere ? '未收到值时使用' : ''
      brief = (p.required ? '运行时需要值 · ' : '') + when + '默认值 ' + defaultText(s, n, p)
    } else if (fallback) brief = '未收到值时' + fallback
    else if (needsWire) brief += '，由连线提供'
    rule = `<div class="row spread"><span class="pin-value">${esc(brief)}</span>
 ${s.readonly || needsWire ? '' : button('rule', '设置', '', 'text-btn', attr)}</div>`
  }
  const meta = n.kind === 'mcp.call' && input ? n.config.inputSchema?.properties?.[p.id] : null
  return `<div class="pin-row">
 <div class="row"><span class="pin ${p.kind}${p.type?.endsWith('[]') ? ' array' : ''}" style="--pin:${pinColor(p)}"></span><b>${esc(p.name)}</b>
 <small>${p.kind === 'exec' ? '执行线' : esc(typeName(p.type, s.catalog))}</small><div class="space"></div>
 ${!s.readonly && expandable(n, p) ? iconButton('expand-fields', '展开' + p.name + '字段', 'expand', attr) : ''}
 ${!s.readonly && !(one && edges.length) && !linkedElsewhere ? iconButton('link', '连接' + p.name, 'network', attr) : ''}</div>
 ${p.targets ? `<small>${esc(p.targets.map((t) => title(s, t[0])).join('、'))}</small>` : ''}
 ${meta ? `<small>${esc(meta.description || meta.type || 'JSON 文本')}</small>` : ''}
 ${from}${linkedElsewhere ? `<small>来自组合外 ${esc(title(s, linkedElsewhere[0]))}</small>` : ''}${rule}</div>`
}

function expandable(n, p) {
  return (
    p.direction === 'out' &&
    p.kind === 'data' &&
    n.kind !== 'composite' &&
    !n.expand?.some((x) => x.id === p.id) &&
    properties(p.type).length > 0
  )
}

function expandFields(s, n, pin) {
  const node = byID(s.g.nodes, n.id)
  const ports = n.ports.filter((p) => expandable(n, p) && (!pin || keyOf(p) === pin))
  const choices = []
  const html = ports
    .map((port) => {
      const fields = properties(port.type).map((f) => {
        const current = node.expand?.find(
          (x) => x.port === port.id && JSON.stringify(x.path) === JSON.stringify(f.path)
        )
        const i = choices.push(current || { id: uid(), port: port.id, path: f.path }) - 1
        return check('field', f.name + ' ' + typeName(f.type), !!current, `value="${i}"`)
      })
      return `<section class="stack subfields"><b>${esc(port.name)} ${esc(typeName(port.type))}</b><div class="field-checks">${fields.join('')}</div></section>`
    })
    .join('')
  modalForm(
    '展开字段 ' + n.name,
    '<small>勾选要单独连线的字段。完整输出会保留，取消勾选会移除对应引脚和连线。</small>' + html,
    '应用到画布',
    async (data) => {
      const keep = (node.expand || []).filter((x) => !ports.some((p) => p.id === x.port))
      const expand = keep.concat(data.getAll('field').map((i) => choices[i]))
      await s.replaceNode({ ...node, inputs: { ...node.inputs }, expand })
    },
    'editor'
  )
}

function ports(s, n) {
  return [
    ['exec', 'in', '执行入口'],
    ['exec', 'out', '执行出口'],
    ['data', 'in', '数据输入'],
    ['data', 'out', '数据输出'],
  ]
    .map(([kind, dir, label]) => {
      const pins = n.ports.filter((p) => p.kind === kind && p.direction === dir)
      return pins.length
        ? `<div class="port-list"><h4>${label}</h4>${pins.map((p) => pinRow(s, n, p)).join('')}</div>`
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
  const v = callAgent(s, n.id)
  if (!v && !source(s.g, [n.id, 'agent'])) return '<small>请在代理输入上选择代理，或设置项目默认代理。</small>'
  return providerCapabilities(byID(S.providers, v?.provider))
}

export function inspect(s) {
  const host = $('#inspection')
  const offset = host.scrollTop
  const [id] = s.ids,
    n = s.view.nodes.get(id)
  const group = byID(s.g.groups, id)
  let html
  if (s.edge != null && s.view.edges[s.edge]) html = edgePanel(s, s.view.edges[s.edge])
  else if (s.ids.length > 1) html = groupControls(s)
  else if (group)
    html = `<h3>${esc(group.name)}</h3><p>${group.members.length} 个节点</p>${s.readonly ? '' : button('ungroup', '取消分组', 'layers', 'btn compact')}`
  else if (n) {
    const composite = n.kind === 'composite'
    const editable = !s.readonly
    const problem = !s.detail && nodeDefinition(n.kind)?.problem
    html = `<div class="row"><h3>${esc(n.name)}</h3><div class="space"></div>
 ${editable ? iconButton('copy-nodes', '复制节点', 'copy') + iconButton('delete-nodes', '删除节点', 'trash') : ''}</div>
 ${composite ? button('enter', '进入组合', 'right', 'btn compact') + (editable ? button('boundary', '管理外部引脚', 'network', 'btn compact') + button('unfold', '在原位置展开', 'layers', 'btn compact') : '') : ''}
 ${problem ? `<p class="notice">${esc(problem)} ${actionLink('settings/modules', '模块管理', 'blocks', 'text-btn')}</p>` : ''}
 ${!composite && editable ? button('configure', '配置节点', 'settings', 'btn compact') : ''}
 ${button('node-help', '节点说明', 'book', 'btn compact', `data-id="${esc(n.id)}" aria-haspopup="dialog"`)}
 ${editable && n.ports.some((p) => expandable(n, p)) ? button('expand-fields', '展开字段', 'expand', 'btn compact') : ''}
 ${n.kind === 'constant' ? jsonPanel('常量值', n.config.value, true) : ''}
 ${n.kind === 'agent.call' && !s.readonly ? '<small>每次调用都从新对话开始。要在下一轮保留上下文，请将会话输出连接到「继续会话」。</small>' + editorCapabilities(s, n) : ''}
 ${n.kind === 'session.continue' ? '<small>沿用会话的代理、模型、工作目录和扩展。可单独配置本轮提示词和具名输入输出。原会话不可用时走失败分支。</small>' : ''}
 ${n.kind === 'session.agent' ? '<small>得到可独立使用的代理配置。将它连接到「调用 Agent」会开启新对话。</small>' : ''}
 ${n.kind === 'document.edit' ? '<small>请提供新标题或新正文。默认用传入文档的版本检查冲突，可在「原版本」指定其他版本。</small>' : ''}
 ${n.kind === 'task.session.get' ? '<small>按名称读取任务关联的会话。可用「是否提供」判断是否已有会话。</small>' : ''}
 ${n.kind === 'task.session.set' ? '<small>同一任务可以按名称保存多段会话。再次设置同名会话会替换原关联。</small>' : ''}
 ${n.kind === 'task.session.remove' ? '<small>仅移除指定名称的关联，原会话仍可通过其他引用继续使用。</small>' : ''}
 ${s.issues
   .filter((d) => d.nodeId === id)
   .map((d) => errMsg(d, s))
   .join('')}`
    if (s.preview) html += ports(s, n) + (n.config ? jsonPanel('配置详情', n.config) : '')
    else if (!s.readonly) {
      html +=
        n.steps
          .map((st) =>
            actionLink('run/' + st.runId + '/' + st.id, '查看执行步骤 #' + st.id, 'activity', 'text-btn')
          )
          .join('') + ports(s, n)
    } else {
      html += s.detail.joinCounts[id] ? joinCounts(s.detail.joinCounts[id]) : ''
      if (s.visit) {
        html += `<div id="arrivals">步骤 ${s.visit.id}</div><div class="stack" id="step-output" data-id="${s.visit.id}"></div>`
      } else
        html += `<p class="hint">${['function', 'variable', 'constant'].includes(n.category) ? '在读取它的动作步骤中查看本次取值。' : '本次执行还未到达这里。'}</p>`
      html += `<details class="values"><summary>查看节点配置</summary>${ports(s, n)}${n.config ? jsonPanel('配置详情', n.config) : ''}</details>`
    }
  } else if (s.preview)
    html = `<h3>版本 v${s.version}</h3><p>${s.g.nodes.length} 个节点，${s.g.edges.length} 条连线，${s.g.variables.length} 个变量</p>
    <p class="hint">选择节点查看当时的配置和连线。</p>`
  else if (s.readonly) html = overview(s)
  else
    html = `<h3>${esc(s.head.name)}</h3><p class="hint">选择节点查看输入和输出，双击节点编辑配置。</p>
    <div class="helper"><p>${s.g.nodes.length} 个节点，${s.g.edges.length} 条连线，${s.g.variables.length} 个变量</p></div>
 ${actionLink('operations', '管理操作', 'bolt', 'text-btn')}${actionLink('types', '管理类型', 'blocks', 'text-btn')}
 ${s.head.busy ? actionLink('history?blueprintId=' + s.bid, '查看正在运行的执行', 'activity', 'text-btn') : ''}`
  const open = [...host.querySelectorAll('details[open] summary')].map((el) => el.textContent)
  const previous = host.querySelector('#step-output')
  host.innerHTML = html
  const output = host.querySelector('#step-output')
  if (output) {
    // 同一步可能从执行节点、错误来源或组合打开。仅在视角不变时复用已结束的日志和输入输出。
    if (previous?.dataset.finishedFor === id && previous.dataset.id === output.dataset.id)
      output.replaceWith(previous)
    else stepDetails(s, output, offset, open)
    s.replay.arrivals(n, $('#arrivals'))
  }
  for (const el of host.querySelectorAll('details'))
    if (open.includes(el.querySelector('summary')?.textContent)) el.open = true
  host.scrollTop = offset
}

function joinCounts(counts) {
  return `<div class="notice">汇合输入计数 ${Object.values(counts)
    .map((v, i) => i + 1 + ' 路 ' + v + ' 次')
    .join('，')}</div>`
}

function overview(s) {
  const { run: r, event: e, retryIds, childEventIds, branches, joinCounts: counts } = s.detail
  const errors = s.steps.filter((st) => st.error).slice(-3)
  const labels = {
    input: '待输入',
    choice: '待选择',
    join: '待汇合',
    agent: '排队中',
    agent_question: '等待回答',
    agent_native: '客户端等待处理',
    agent_limit: '等待额度恢复',
    workspace_review: '等待验收',
    handoff: '核对交接内容',
    buttons: '待选择',
    confirm: '待确认',
    breakpoint: '断点暂停',
    delay: '延时中',
    condition: '等待条件',
  }
  const tasks = r.taskIds.filter((id) => S.cards.some((c) => c.task.id === id))
  return `<h3>本次执行</h3><div class="row spread">${badge(r.status)}
 <time ${r.finishedAt ? '' : `data-start="${r.createdAt}"`}>${duration(r.createdAt, r.finishedAt)}</time></div>
 ${actionLink('event/' + e.id, eventName(e), 'bolt', 'btn compact')}
 ${e.parentRunId ? actionLink('run/' + e.parentRunId + '/' + e.parentStepId, '查看上游步骤', 'network', 'text-btn') : ''}
 ${tasks.map((id) => actionLink('task/' + id, '任务 #' + id, 'file', 'text-btn')).join('')}
 ${branches.length ? `<h4>当前分支</h4>${branches.map((b) => button('step', esc(b.id.slice(0, 5) + ' ' + title(s, b.nodeId) + ' ' + (labels[b.waitingFor] || statusNames[b.phase])), 'right', 'text-btn', `data-step="${b.stepId}"`)).join('')}` : ''}
 ${Object.entries(counts)
   .map(([id, c]) => '<small>' + esc(title(s, id)) + '</small>' + joinCounts(c))
   .join('')}
 ${s.steps
   .filter((st) => st.requestId && ['waiting', 'calling'].includes(st.phase))
   .map((st) =>
     requestButton(
       st.requestId,
       (s.layout[st.nodeId].kind === 'debug.break' ? '检查 ' : '回答 ') + title(s, st.nodeId)
     )
   )
   .join('')}
 ${errors
   .map((st) => button('step', esc(st.error.message), 'error', 'issue', `data-step="${st.id}"`))
   .join('')}
 ${s.detail.errorCount > errors.length ? button('show-errors', '查看全部 ' + s.detail.errorCount + ' 条错误', 'list', 'text-btn') : ''}
 ${r.retryOf ? actionLink('run/' + r.retryOf, '查看原始执行', 'history', 'text-btn') : ''}
 ${retryIds.map((id, i) => actionLink('run/' + id, '重试 ' + (i + 1), 'refresh', 'text-btn')).join('')}
 ${childEventIds.length ? `<h4>下游事件</h4>${childEventIds.map((id, i) => actionLink('event/' + id, '触发 ' + (i + 1), 'bolt', 'text-btn')).join('')}` : ''}
 <p class="hint">选择步骤查看输入、输出和日志。点击空白处回到执行概览。</p>`
}

const tokenLabels = {
  inputTokens: '输入',
  outputTokens: '输出',
  cachedInputTokens: '缓存命中',
  cacheWriteTokens: '写入缓存',
  reasoningTokens: '推理',
  totalTokens: '总计',
}

function callInfo(call) {
  if (!call) return ''
  const { requested: r, reported } = call
  if (r?.command) return jsonPanel('命令 ' + r.command.name, r)
  if (r?.path) return jsonPanel('写入文件', r.path)
  if (!r?.agent) return jsonPanel('工具调用', call)
  const extra = modelSummary(r.agent.provider, r.effectiveModelOptions)
  const mode = { project: '跟随项目', profile: '指定配置', wire: '来自连线', literal: '自定义代理', session: '继续会话' }
  return `<dl class="report">
 <dt>本次代理</dt><dd>${esc(providerName(r.agent.provider))}</dd>
 ${reported?.corrections ? `<dt>自动修正</dt><dd>${esc(reported.corrections)} 次</dd>` : ''}
 <dt>来源</dt><dd>${esc([mode[r.source], r.profileName || r.sourceNode].filter(Boolean).join(' '))}</dd>
 ${r.directory ? `<dt>工作目录</dt><dd>${esc(r.directory)}</dd>` : ''}
 ${r.timeout ? `<dt>超时</dt><dd>${esc(r.timeout)} 秒</dd>` : ''}
 <dt>请求模型</dt><dd>${esc(r.effectiveModel || '代理默认')}</dd>
 ${extra ? `<dt>模型设置</dt><dd>${esc(extra)}</dd>` : ''}
 <dt>报告模型</dt><dd>${esc(reported?.model || '未提供')}</dd>
 ${reported?.calls != null ? `<dt>实际调用</dt><dd>${reported.calls} 次（含自动修正）</dd>
 <dt>累计耗时</dt><dd>${callDuration(reported.durationMs)}</dd>
 <dt>用量上报</dt><dd>${reported.usageCalls || 0} / ${reported.calls} 次调用提供了总词元数</dd>` : ''}
 <dt>用量（词元）</dt><dd>${esc(
   Object.entries(reported?.usage || {})
     .map(([k, v]) => (tokenLabels[k] || k) + ' ' + v.toLocaleString('zh-CN'))
     .join('，') || '未提供'
 )}</dd></dl>${r.prompt ? `<details class="values"><summary>本次提示词</summary><pre class="path">${esc(r.prompt)}</pre></details>` : ''}${providerCapabilities(byID(S.providers, r.agent.provider))}${jsonPanel('调用选项与扩展', call)}`
}
async function stepDetails(s, holder, offset, open) {
  try {
    const d = await request('runs/' + s.id + '/steps/' + holder.dataset.id)
    if (!holder.isConnected) return
    const { step, inputs, outputs, logs, call, functions } = d
    s.visit = step
    const kind = s.layout[step.nodeId].kind
    const waiting = ['waiting', 'calling'].includes(step.phase)
    const raw = outputs?.raw
    const rawLabel = step.error && ['agent.call', 'session.continue'].includes(kind)
      ? '原始回复'
      : portAt(s.layout[step.nodeId], 'out:raw')?.name
    const text = logs
      .filter((l) => l.kind === 'display')
      .map((l) => l.message)
      .join('\n')
    const progress = logs.filter((l) => l.kind !== 'display')
    holder.innerHTML = `<div class="row spread">${badge(step.phase, stepLabel(kind, step))}<time ${step.finishedAt ? '' : `data-start="${step.startedAt || step.createdAt}"`}>${duration(step.startedAt || step.createdAt, step.finishedAt)}</time></div>
 ${step.error ? errMsg(step.error, s) : ''}
 ${step.requestId && waiting ? requestButton(step.requestId, kind === 'debug.break' ? '查看断点' : '回答请求') : ''}
 ${step.wakeAt ? `<small>${stamp(step.wakeAt)}${kind === 'delay' ? ' 继续' : ['agent.call', 'session.continue'].includes(kind) ? ' 再次调用' : ' 再次检查'}</small>` : ''}
 ${kind.startsWith('ui.diff.') && outputs?.comparison ? comparison(outputs.comparison) : text ? (outputs.format === 'plain' ? `<pre class="path">${esc(text)}</pre>` : markdown(text)) : ''}
 ${call?.reported?.summary ? `<details class="values" open><summary>执行说明</summary><pre class="path">${esc(call.reported.summary)}</pre></details>` : ''}
 ${call?.requested?.command ? commandOutput(outputs) : ''}${raw ? `<details class="values" open><summary>${esc(rawLabel)}</summary><pre class="path">${esc(raw)}</pre></details>` : ''}
 ${['agent.call','session.continue'].includes(kind) ? actionLink('agent-calls/' + step.id, '查看 Agent 调用', 'robot') : ''}
 ${callInfo(call)}${jsonPanel('本次输入', inputs)}${jsonPanel('本次输出', outputs)}
 ${functions?.length || Object.keys(functions || {}).length ? jsonPanel('同步函数取值', functions) : ''}
 ${progress.length ? `<div class="step-logs"><h4>运行日志</h4>${progress.map((l) => `<div><time>${stamp(l.createdAt)}</time><p>${esc(l.message)}</p></div>`).join('')}</div>` : ''}
 ${actionLink('event/' + s.detail.event.id, '查看触发事件', 'bolt', 'text-btn')}`
    if (step.finishedAt) holder.dataset.finishedFor = s.ids[0]
    for (const el of holder.querySelectorAll('details'))
      if (open.includes(el.querySelector('summary')?.textContent)) el.open = true
    $('#inspection').scrollTop = offset
  } catch (err) {
    if (holder.isConnected) holder.textContent = err.message
  }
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
    'expand-fields': ({ pin }) => expandFields(s, node(), pin),
    rule: ({ pin, id = s.ids[0], mode }) => ruleForm(s, id, portAt(s.view.nodes.get(id), pin), mode),
    link: ({ pin, id = s.ids[0] }) => {
      const target = s.view.nodes.get(id)
      wire(s, target, portAt(target, pin))
    },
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
    'error-source': () => s.focus(s.visit.error.nodeId, s.visit),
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
      changed(S.project.id)
    },
    'stop-chain': async () => {
      if (
        !(await confirmAction(
          '停止整条事件链？',
          '本次执行、上游和下游事件中的所有未结束执行及并行分支都会停止。已经产生的修改会保留。',
          '停止整条事件链'
        ))
      )
        return
      const result = await post('events/' + s.detail.event.id + '/stop', {})
      changed(s.head.projectId)
      toast(result.stopped ? '已停止事件链中的 ' + result.stopped + ' 次执行' : '事件链已结束')
    },
    retry: async ({ mode }) => {
      const r = await post('runs/' + s.id + '/retry', { mode })
      navigateOrRefresh('run/' + r.id, r.projectId)
    },
  }
}
