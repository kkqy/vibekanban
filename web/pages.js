import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  button,
  iconButton,
  empty,
  agentMark,
  date,
  showModal,
  projectName,
  providerName,
  byID,
  actionLink,
  select,
  input,
  option,
  request,
  runRow,
  taskEvents,
  statusNames,
} from './ui.js'
import { projectPicker, requestButton } from './board.js'
import { jsonPanel } from './detail.js'
import { providerCapabilities } from './fields.js'
export const install = {
  codex: 'npm install -g @openai/codex\ncodex login',
  claude: 'npm install -g @anthropic-ai/claude-code\nclaude auth login',
  gemini: 'npm install -g @google/gemini-cli\ngemini',
  opencode: 'npm install -g opencode-ai\nopencode auth login',
  api: 'VK_API_BASE=https://api.openai.com/v1\nVK_API_KEY=你的密钥\nVK_MODEL=模型名称',
}
const hints = {
  codex: '使用 Codex CLI 执行工作区任务。',
  claude: '使用 Claude Code 编辑和检查文件。',
  gemini: '使用 Gemini CLI 处理需求。',
  opencode: '使用 OpenCode 中配置的模型。',
  api: '连接兼容 OpenAI 的模型，支持文件和 MCP 工具。',
}

export function agentsPage() {
  const { project, profiles, providers } = state
  return `<div class="page-title"><div class="title-group"><h1>代理库</h1><span class="total">${profiles.length}</span></div>
 ${button('profile-new', '新建代理配置', 'plus', 'btn primary')}</div>
 <div class="toolbar">${project ? projectPicker() : ''}<p class="hint">配置可跨项目使用，蓝图还可为单次调用指定模型和扩展。</p></div>
 <div class="agent-grid">${profiles
   .map((p) => {
     const v = p.value
     const current = project?.defaultProfileId === p.id
     const attrs = `data-id="${p.id}"`
     return `<section class="panel agent-panel">
 <div class="row">${agentMark(v.provider)}<h2>${esc(p.name)}</h2>${current ? '<span class="badge done">项目默认</span>' : ''}</div>
 <p>${esc(providerName(v.provider))} · ${esc(v.model || '默认模型')}<br>${v.mcpIds.length} 个 MCP 服务 · ${v.skillIds.length} 项技能</p>
 <div class="row spread">${byID(providers, v.provider)?.available ? '<span class="agent-state ok"><span class="dot"></span>可用</span>' : '<small>待配置接入</small>'}
 <div class="actions">${project && !current ? button('profile-default', '设为默认', '', 'text-btn', attrs) : ''}
 ${iconButton('profile-copy', '复制代理配置', 'copy', attrs)}${button('profile-edit', '编辑', 'edit', 'btn compact', attrs)}</div></div></section>`
   })
   .join('')}</div>
 ${profiles.length ? '' : empty('robot', '还没有代理配置', '安装命令行代理或配置兼容接口后，创建一份可在不同任务中复用的配置。')}
 <div class="section-title row spread"><h2>可用接入</h2>${button('reload', '重新检测', 'refresh', 'btn compact')}</div>
 <div class="agent-grid">${providers
   .map(
     (a) => `<section class="panel agent-panel">
 <div class="row">${agentMark(a.id)}<h3>${esc(a.name)}</h3></div>
 <p>${esc(hints[a.id])}<br>${a.sessions ? '支持显式续接会话' : '当前接入每次新建会话'} · ${a.usage ? '可报告用量' : '用量未提供'}</p>${providerCapabilities(a)}
 <div class="row spread"><span class="agent-state ${a.available ? 'ok' : ''}"><span class="dot"></span>${a.id === 'api' ? (a.available ? esc(a.models[0]) : '待配置') : a.available ? '已检测到命令' : '未安装'}</span>
 ${button('setup', a.available ? '使用说明' : '配置说明', '', 'btn compact', `data-agent="${a.id}"`)}</div></section>`
   )
   .join('')}</div>`
}

export function setupAgent(id) {
  const a = state.data.agents.find((item) => item.id === id)
  showModal(
    a.name,
    `<div class="modal-body guide">
    <p>${
      id === 'api'
        ? '在运行看板的环境里设置模型参数后重启。接口需支持 Chat Completions 和工具调用。本地免密模型可省略密钥。'
        : '在看板所在环境中安装命令行工具并登录。安装后，回到代理库重新检测。'
    }</p>
    <pre>${esc(install[id])}</pre>
    ${id !== 'api' ? '<p>若使用容器，请在容器中配置代理凭据。检测到命令只表示程序已安装。</p>' : ''}
    <p>代理配置和蓝图均可指定模型、MCP 服务和技能。蓝图会根据具名输出检查回复的字段和类型。</p>
    <p>${id === 'api' ? '通过连线传入会话标识可继续对话，模型和用量以接口返回为准。' : '当前命令行接入逐次启动，暂不支持续接会话和获取用量。'}</p>
  </div><footer>${button('close', '知道了', '', 'btn primary')}</footer>`
  )
}

export function extensionsPage() {
  const all = state.data.extensions
  const items = all.filter((ext) => !state.kind || ext.kind === state.kind)
  const tabs = [
    ['', '全部'],
    ['mcp', 'MCP 服务'],
    ['skill', 'Skills'],
  ]
  return `<div class="page-title"><div class="title-group"><h1>扩展库</h1><span class="total">${all.length}</span></div>
      ${button('import', '导入扩展', 'plus', 'btn primary')}</div>
    <p class="subtitle">从已有代理导入工具和技能，在代理配置和蓝图中按需选用。</p>
    <div class="tabs">${tabs.map(([id, label]) => `<button data-do="kind" data-kind="${id}" aria-pressed="${state.kind === id}">${label} <small>${all.filter((e) => !id || e.kind === id).length}</small></button>`).join('')}</div>
    ${
      items.length
        ? `<div class="ext-grid">${items
            .map((ext) => {
              const mcp = ext.kind === 'mcp'
              return `<section class="panel ext-panel">
        <div class="row"><span class="ext-icon ${ext.kind}">${icon(mcp ? 'plug' : 'skill', 21)}</span><h2>${esc(ext.name)}</h2>
          <div class="space"></div>${iconButton('remove-ext', '移除扩展', 'trash', `data-ext="${esc(ext.id)}"`)}
        </div>
        <p>${esc(ext.description || '自定义技能')}</p>
        <div class="row spread"><span class="source" title="${esc(ext.source)}">${esc(ext.source)}</span>
          ${mcp ? button('test', '测试连接', 'activity', 'btn compact', `data-ext="${esc(ext.id)}"`) : '<span class="badge">Skill</span>'}</div>
        </section>`
            })
            .join('')}</div>`
        : empty(
            'blocks',
            '还没有' + (state.kind === 'mcp' ? ' MCP 服务' : state.kind === 'skill' ? '技能' : '扩展'),
            '可扫描本机配置，也可以上传 JSON、TOML 或 SKILL.md 文件。',
            button('import', '从已有代理导入', 'download')
          )
    }`
}

export function requestsPage() {
  const projectId = state.query.get('projectId')
  const list = state.requests.filter((q) => !projectId || q.projectId === projectId)
  const prompts = {
    breakpoint: '执行已暂停，请检查数据',
    buttons: '请选择下一步',
    input: '请填写信息',
    choice: '请选择条目',
  }
  return `<div class="page-title"><div class="title-group"><h1>待处理</h1><span class="total">${list.length}</span></div>${button('reload', '刷新', 'refresh')}</div>
 <p class="subtitle">${projectId ? esc(projectName(projectId)) + ' · ' + actionLink('requests', '查看所有项目', '', 'text-btn') : '所有项目中正在等待回答的请求。'} 稍后处理会保留当前进度。</p>
 ${
   list.length
     ? `<div class="stack">${list
         .map(
           (q) => `<article class="panel row spread wrap">
 <div class="stack"><h2>${esc(q.prompt || prompts[q.kind])}</h2>
 <span class="muted">${esc(projectName(q.projectId))} · ${date(q.createdAt)} · ${q.kind === 'breakpoint' ? '断点' : q.kind === 'buttons' ? '选择下一步' : q.kind === 'input' ? '填写信息' : q.multiple ? '多选' : '单选'}
 ${q.taskIds.map((id) => actionLink('task/' + id, '任务 #' + id, '', 'text-btn')).join(' ')}</span></div>
 <div class="actions">${actionLink('run/' + q.runId + '/' + q.stepId, '查看执行', 'network', 'btn compact')}${requestButton(q.id, q.kind === 'breakpoint' ? '查看断点' : '现在回答')}</div></article>`
         )
         .join('')}</div>`
     : empty('inbox', '没有待处理的请求', '蓝图需要输入或选择时，请求会出现在这里。')
 }`
}

export function historyPage() {
  const q = state.query,
    events = q.has('events')
  const options = (field, all, items) =>
    option('', all, q.get(field)) + items.map((p) => option(p.id, p.name, q.get(field))).join('')
  return `<div class="page-title"><h1>执行记录</h1>${button('reload', '刷新', 'refresh')}</div>
 <div class="toolbar">${projectPicker()}<div class="tabs">
 ${['执行明细', '按事件分组'].map((name, i) => `<a href="#history${i ? '?events=1' : ''}" ${!!i === events ? 'aria-current="page"' : ''}>${name}</a>`).join('')}</div></div>
 <form class="history-filters">
 ${
   events
     ? '<input type="hidden" name="events" value="1">' +
       select('operationId', '操作', options('operationId', '全部事件', state.catalog.operations))
     : select('blueprintId', '蓝图', options('blueprintId', '全部蓝图', state.blueprints)) +
       select(
         'status',
         '状态',
         options(
           'status',
           '全部状态',
           ['queued', 'running', 'waiting', 'completed', 'failed', 'stopped'].map((id) => ({
             id,
             name: statusNames[id],
           }))
         )
       ) +
       input('taskId', '任务编号', q.get('taskId'), 'type="number" min="1" placeholder="编号"') +
       input('from', '开始日期', q.get('from'), 'type="date"') +
       input('to', '结束日期', q.get('to'), 'type="date"')
 }
 <button class="btn compact" type="submit">${icon('filter', 15)}筛选</button>${actionLink('history' + (events ? '?events=1' : ''), '重置', '', 'text-btn')}</form>
 <div id="history"></div>`
}
export function eventName(ev) {
  return ev.operationName || taskEvents[ev.kind] || '触发事件'
}
function group({ event: ev, runs }, single = false) {
  const title = eventName(ev)
  const task = ev.task || ev.after || ev.before
  const entries = new Map()
  for (const r of runs) {
    if (!entries.has(r.blueprintId)) entries.set(r.blueprintId, new Set())
    entries.get(r.blueprintId).add(r.entryId)
  }
  return `<section class="panel event-group stack">
 <div class="row spread wrap">
 ${single ? '' : actionLink('event/' + ev.id, title, 'bolt', 'link')}
 <div class="row wrap"><small>${date(ev.createdAt)} · ${ev.source === 'user' ? '用户触发' : '蓝图触发'} · ${runs.length} 次执行</small>
 ${ev.parentRunId ? actionLink('run/' + ev.parentRunId + '/' + ev.parentStepId, '上游执行', 'network', 'text-btn') : ''}</div></div>
 ${task ? `<p>${!state.cards.some((c) => c.task.id === task.id) ? esc(task.title) + ' · 已删除' : actionLink('task/' + task.id, '#' + task.id + ' ' + task.title, 'file', 'text-btn')}</p>` : ''}
 ${single ? jsonPanel('事件数据', ev) : ''}
 ${
   runs.length
     ? `<div class="history-list">${runs
         .map((r) => {
           const ids = entries.get(r.blueprintId)
           return runRow(ids.size === 1 ? r : { ...r, entryNumber: [...ids].indexOf(r.entryId) + 1 })
         })
         .join('')}</div>`
     : '<small>该事件没有关联执行</small>'
 }</section>`
}

export async function renderHistory() {
  const target = $('#history')
  const q = new URLSearchParams(state.query)
  const events = q.has('events')
  q.delete('events')
  q.set('projectId', state.project.id)
  for (const key of ['from', 'to']) {
    if (!q.get(key)) continue
    const d = new Date(q.get(key) + 'T00:00:00')
    if (key === 'to') d.setDate(d.getDate() + 1)
    q.set(key, d.toISOString())
  }
  const { items, nextCursor } = await request((events ? 'events' : 'runs') + '?' + q)
  const page = new URLSearchParams(state.query)
  page.delete('cursor')
  const first = state.query.has('cursor') ? actionLink('history?' + page, '返回第一页') : ''
  page.set('cursor', nextCursor)
  const rows = items.map((x) => (events ? group(x) : runRow(x))).join('')
  target.innerHTML =
    (rows
      ? `<div class="${events ? 'stack' : 'history-list'}">${rows}</div>`
      : empty('history', '暂无执行记录', '可更换筛选条件，或在看板上触发操作。')) +
    `<div class="pagination row">${first}${nextCursor ? actionLink('history?' + page, '下一页', 'right') : ''}</div>`
}

export function eventPage(data) {
  return `<div class="page-title"><h1>${esc(eventName(data.event))}</h1>${actionLink('history?events=1', '全部事件', 'history')}</div>
 <p class="subtitle">${esc(projectName(data.event.projectId))} · 本次触发</p>${group(data, true)}`
}
export function systemInfo(online) {
  const { data } = state
  const fields = [
    ['连接状态', online ? '已连接' : '正在重连'],
    ['待处理', state.requests.length + ' 个请求'],
    ['运行中代理', data.activeAgents + ' / ' + data.concurrency],
    ['单次调用时限', data.timeout],
    ['当前版本', data.version],
  ]
  showModal(
    '运行状态',
    `<div class="modal-body"><dl>${fields.map(([k, v]) => `<dt>${k}</dt><dd>${esc(v)}</dd>`).join('')}</dl></div>`,
    'small'
  )
}

export function keyboardHelp() {
  const keys = [
    ['新建任务', 'C'],
    ['搜索任务', '/'],
    ['提交任务', 'Ctrl / ⌘ + Enter'],
    ['保存蓝图', 'Ctrl / ⌘ + S'],
    ['撤销与重做', 'Ctrl / ⌘ + Z / Shift + Z'],
    ['关闭窗口', 'Esc'],
    ['键盘快捷键', '?'],
  ]
  showModal(
    '键盘快捷键',
    `<div class="modal-body shortcuts-list">${keys.map(([text, key]) => `<div class="row spread"><span>${text}</span><kbd>${key}</kbd></div>`).join('')}</div>`,
    'small'
  )
}
