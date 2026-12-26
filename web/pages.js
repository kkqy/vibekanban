import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  button,
  iconButton,
  empty,
  defaultAgent,
  agentMark,
  date,
  api,
  showModal,
} from './ui.js'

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
  const active = defaultAgent()
  return `<div class="page-title"><h1>代理管理</h1>${button('reload', '重新检测', 'refresh')}</div>
    <p class="subtitle">新任务会优先使用此浏览器选定的默认代理。命令行代理需在运行看板的机器上登录。</p>
    <div class="agent-grid">${state.data.agents
      .map(
        (a) => `
      <section class="panel agent-panel">
        <div class="row">
          ${agentMark(a.id)}<h2>${esc(a.name)}</h2>
          ${active === a.id ? '<span class="badge done">默认</span>' : ''}
        </div>
        <p>${hints[a.id]}</p>
        <div class="row spread">
          <span class="agent-state ${a.available ? 'ok' : ''}"><span class="dot"></span>
            ${a.id === 'api' ? (a.available ? esc(a.model) : '待配置') : a.available ? '已检测到命令' : '未安装'}
          </span>
          <div class="actions">
            ${a.available && active !== a.id ? button('default', '设为默认', '', 'text-btn', `data-agent="${a.id}"`) : ''}
            ${button('setup', a.available ? '使用说明' : '配置说明', '', 'btn compact', `data-agent="${a.id}"`)}
          </div>
        </div>
      </section>`
      )
      .join('')}</div>
    <section class="panel info-row">
      ${icon('network', 23)}<div><h2>多代理协作</h2>
      <p>新建任务时选择协作模式。主代理先规划分工，子代理并行执行，再由主代理整合并检查结果。</p></div>
      ${button('new', '新建任务', 'plus')}
    </section>`
}

export function setupAgent(id) {
  const a = state.data.agents.find((item) => item.id === id)
  showModal(
    a.name,
    `<div class="modal-body guide">
    <p>${
      id === 'api'
        ? '在运行看板的环境里设置模型参数后重启。接口需支持 Chat Completions 和工具调用。本地免密模型可省略密钥。'
        : '在看板所在环境中安装命令行工具并登录。安装后，回到代理管理页面重新检测。'
    }</p>
    <pre>${esc(install[id])}</pre>
    ${id !== 'api' ? '<p>若使用容器，请在容器中配置代理凭据。检测到命令只表示程序已安装。</p>' : ''}
    <p>创建任务时可另选模型、MCP 服务和技能。</p>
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
    <p class="subtitle">从已有代理导入工具和技能，创建任务时按需选用。</p>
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

export function historyPage() {
  return `<div class="page-title"><h1>执行记录</h1>${button('reload', '刷新', 'refresh')}</div>
    <p class="subtitle">最近的状态变化和代理回复。选择一条记录查看任务详情。</p>
    <div id="history"><div class="loading"><span class="spinner"></span>正在加载…</div></div>`
}

export async function renderHistory() {
  const events = await api('history')
  if (!$('#history')) return
  const tasks = new Map((state.data.tasks || []).map((t) => [t.id, t]))
  $('#history').innerHTML = events.length
    ? `<div class="history-list">${events
        .map(
          (e) => `
    <button class="history-row" data-do="detail" data-id="${e.taskId}">
      <span class="event-icon ${e.kind}">${icon({ status: 'history', start: 'bolt', result: 'check', error: 'error' }[e.kind], 16)}</span>
      <span><span class="row"><b>${esc(tasks.get(e.taskId)?.title)}</b><span class="card-id">VK-${e.taskId}</span>
        <span class="muted actor">${esc(e.actor)}</span></span>
      <span class="summary">${esc(e.text.slice(0, 300))}</span></span>
      <time>${date(e.at)}</time>
    </button>`
        )
        .join('')}</div>`
    : empty('history', '暂无执行记录', '创建任务后，这里会记录任务进度。', button('new', '新建任务', 'plus'))
}

export function systemInfo(online) {
  const { data } = state
  const tasks = data.tasks || []
  const fields = [
    ['连接状态', online ? '已连接' : '正在重连'],
    ['运行中', tasks.filter((t) => t.status === 'running').length + ' 个任务'],
    ['排队中', tasks.filter((t) => t.status === 'queued').length + ' 个任务'],
    ['运行中代理', data.activeAgents + ' / ' + data.concurrency],
    ['单次任务时限', data.timeout],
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
    ['关闭窗口', 'Esc'],
    ['键盘快捷键', '?'],
  ]
  showModal(
    '键盘快捷键',
    `<div class="modal-body shortcuts-list">${keys.map(([text, key]) => `<div class="row spread"><span>${text}</span><kbd>${key}</kbd></div>`).join('')}</div>`,
    'small'
  )
}
