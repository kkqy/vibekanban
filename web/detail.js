import { icon } from './icons.js'
import {
  state as S,
  $,
  esc,
  button,
  iconButton,
  date,
  stamp,
  api,
  badge,
  empty,
  request,
  runRow,
  byID,
  graphName,
  providerName,
  actionLink,
  jsonText,
  changed,
  modalForm,
  patch,
  projectPath,
  option,
  select,
  toast,
} from './ui.js'
import { documentChoices, documentOptions } from './document-options.js'
import { requestButton, operationButtons, taskStatus } from './board.js'
import MarkdownIt from './vendor/markdown.js'

const md = new MarkdownIt({ html: false, breaks: true })
export function markdown(value) {
  return `<div class="markdown">${md.render(String(value ?? ''))}</div>`
}
export function jsonPanel(title, value, open = false) {
  return `<details class="values" ${open ? 'open' : ''}><summary>${esc(title)}</summary><pre class="path">${jsonText(value)}</pre></details>`
}

function renderDiff(diff) {
  if (!diff) return '<p class="hint">没有差异</p>'
  const lines = diff.split('\n').map((line) => {
    const type = line.startsWith('+')
      ? 'plus'
      : line.startsWith('-')
        ? 'minus'
        : line.startsWith('@@')
          ? 'range'
          : ''
    return `<span class="${type}">${esc(line)}</span>`
  })
  return `<pre class="diff">${lines.join('\n')}</pre>`
}

// 以相同行为锚点，从两个文本的当前位置向后对齐，避免整段插入后行号错位。
export function comparison({ title, before = '', after = '', diff }) {
  if (diff === undefined && before !== after) {
    const a = before ? before.split('\n') : []
    const b = after ? after.split('\n') : []
    const index = new Map()
    for (let j = b.length - 1; j >= 0; j--) {
      if (!index.has(b[j])) index.set(b[j], [])
      index.get(b[j]).push(j)
    }
    const lines = []
    let j = 0
    for (const line of a) {
      const possible = index.get(line)
      while (possible?.length && possible.at(-1) < j) possible.pop()
      if (!possible?.length) {
        lines.push('- ' + line)
        continue
      }
      const match = possible.pop()
      while (j < match) lines.push('+ ' + b[j++])
      lines.push('  ' + b[j++])
    }
    while (j < b.length) lines.push('+ ' + b[j++])
    diff = lines.join('\n')
  }
  return `<div class="change-preview"><b>${esc(title || '变更对比')}</b>${renderDiff(diff)}</div>`
}

function eventsList(events) {
  return `<div class="timeline">${events
    .map(
      (e) => `<div class="event ${esc(e.kind)}">
    <div class="row"><span class="dot"></span><b>${esc(e.actor)}</b><time title="${date(e.at)}">${stamp(e.at)}</time></div>
    ${
      e.text.length > 500
        ? `<details><summary>查看${e.kind === 'result' ? '回复' : '完整记录'}</summary><pre>${esc(e.text)}</pre></details>`
        : `<pre>${esc(e.text)}</pre>`
    }
    </div>`
    )
    .join('')}</div>`
}
async function filesList(t) {
  const host = $('#artifacts')
  if (!host || !t.workspace) return
  try {
    const { files, diff } = await api('tasks/' + t.id + '/files')
    const links = (files || [])
      .map(
        (path) => `<a href="/api/tasks/${t.id}/file?path=${encodeURIComponent(path)}" download>
        ${icon('file', 17)}<span>${esc(path)}</span>${icon('download', 16)}</a>`
      )
      .join('')
    host.innerHTML = `<div class="row spread"><h3>${t.project ? '变更文件' : '任务文件'}</h3>
      ${diff ? `<a class="btn compact" href="/api/tasks/${t.id}/patch" download>${icon('download', 16)}下载补丁</a>` : ''}</div>
      <div class="file-list">${links || (diff ? '' : '<p class="hint">尚未产生文件变更。</p>')}</div>
      ${diff ? `<h3>与 ${esc(t.baseCommit.slice(0, 8))} 的差异</h3>${renderDiff(diff)}` : ''}`
  } catch (err) {
    host.innerHTML = `<p class="warning">${esc(err.message)}</p>`
  }
}

function sessionsList(sessions) {
  return `<div class="stack">${sessions.map((s) =>
    `<div class="detail-session row wrap">${icon('session', 16)}<b>${esc(s.name)}</b>
      <small>${esc(providerName(s.provider))}</small><code>${esc(s.id.slice(0, 8))}</code>
      ${s.directoryChanged ? '<small class="warning">目录已变更，无法续接</small>' : ''}
      <span class="space"></span><time>${date(s.updatedAt)}</time></div>`
  ).join('')}</div>`
}

export const taskDocumentActions = {
  'link-document': async ({ id }) => {
    const pid = S.project.id
    const [choices, linked] = await Promise.all([documentChoices(pid), request(projectPath('documents?taskId=' + id))])
    const used = new Set(linked.map(d => d.id))
    choices.documents = choices.documents.filter(d => !used.has(d.id))
    if (!choices.documents.length) {
      toast(used.size ? '已关联全部文档' : '请先在项目文档中新建文档')
      return
    }
    const selected = choices.documents.length === 1 ? choices.documents[0].id : null
    modalForm('关联文档',
      select('documentId', '项目文档', option('', '请选择文档') + documentOptions(selected, choices), 'required'),
      '关联', async data => {
        await patch('projects/' + pid + '/documents/' + data.get('documentId'), { action: 'link', taskId: Number(id) })
        changed(pid)
      })
  },
  'unlink-document': async ({ id, documentId }) => {
    await patch(projectPath('documents/' + documentId), { action: 'unlink', taskId: Number(id) })
    changed(S.project.id)
    toast('已解除文档关联')
  },
}

function overview({ card: { task: t, requestIds, activeRuns }, runs, sessions = [], documents = [] }) {
  const meta = `<dl class="detail-meta"><dt>当前项目</dt><dd>${esc(S.project.name)}</dd>
 <dt>创建时间</dt><dd>${date(t.createdAt)}</dd>
 <dt>最近更新</dt><dd>${date(t.updatedAt)}</dd>
 ${t.completedAt ? `<dt>完成时间</dt><dd>${date(t.completedAt)}</dd>` : ''}
 ${t.archivedAt ? `<dt>归档时间</dt><dd>${date(t.archivedAt)}</dd>` : ''}</dl>`
  const requests = requestIds.map((id) => requestButton(id, byID(S.requests, id)?.prompt || '待回答')).join('')
  const body = `<div><h3>任务内容</h3>${t.content ? markdown(t.content) : '<p class="hint">还没有补充说明</p>'}</div>
    ${operationButtons(t.id)}
    <section class="stack"><div class="row spread"><h3>关联文档</h3>
      ${button('link-document', '添加关联', 'plus', 'text-btn', `data-id="${t.id}"`)}</div>
      ${documents.map(d => `<div class="row detail-document">
        ${actionLink('documents/' + d.id + '?projectId=' + t.projectId, d.title, 'file', 'text-btn')}
        <small>v${d.version}</small><span class="space"></span>
        ${iconButton('unlink-document', '解除与「' + d.title + '」的关联', 'close', `data-id="${t.id}" data-document-id="${esc(d.id)}"`)}
      </div>`).join('') || '<small>还没有关联文档</small>'}</section>`
  const latest = runs.length ? `<div><div class="row spread"><h3>${activeRuns.length ? '正在处理' : '最近一次执行'}</h3>
    ${actionLink('task/' + t.id + '/runs', '全部执行', 'right', 'text-btn')}</div>
    <div class="history-list">${(activeRuns.length ? activeRuns : runs.slice(0, 1)).map(runRow).join('')}</div></div>` : ''
  const related = sessions.length ? `<div class="stack"><div class="row spread"><h3>关联会话</h3>
    ${actionLink('task/' + t.id + '/sessions', '查看全部', 'right', 'text-btn')}</div>${sessionsList(sessions.slice(0, 2))}</div>` : ''
  const current = requestIds.length ? '等待回答' : activeRuns.length ? '正在处理' : t.completedAt ? '已完成' : '待处理'
  const trail = `<div class="row wrap work-trail">${icon('check', 16)}创建任务${icon('arrow', 16)}<b>${current}</b>
    ${icon('arrow', 16)}${actionLink('task/' + t.id + '/results', '查看成果', 'file', 'text-btn')}</div>`
  if (S.style === 'd') return `<div class="stack detail-section">${trail}${requests}${latest}${body}${related}${meta}</div>`
  if (S.style === 'c') return `<div class="detail-section detail-sheet"><div class="stack">${requests}${body}</div>
    <div class="stack">${meta}${latest}${related}</div></div>`
  return `<div class="stack detail-section">${requests}${body}${latest}${related}${meta}</div>`
}

export function commandOutput({ code, stdout, stderr }) {
  return `<b>退出码 ${esc(code ?? '未启动')}</b>${stdout ? `<pre class="path">${esc(stdout)}</pre>` : ''}${stderr ? `<pre class="path warning">${esc(stderr)}</pre>` : ''}`
}

function results(data) {
  const entries = data.results.map((item) => {
    const r = byID(data.runs, item.runId)
    const { raw, session, sessionId, ...out } = item.outputs || {}
    const { comparison: pair, noteTaskId, files, format, ...fields } = raw === undefined ? out : {}
    const named = raw === undefined ? fields : out
    const display = named.text ?? named.report ?? raw
    return `<section class="panel output">
  <div class="row spread">${actionLink('run/' + item.runId + '/' + item.stepId, graphName(r.blueprintId) + ' / 步骤 ' + item.stepId, 'network', 'text-btn')}<time>${date(item.finishedAt)}</time></div>
  ${noteTaskId ? '<b>任务记录</b>' : ''}${pair ? comparison(pair) : display ? (format === 'plain' ? `<pre class="path">${esc(display)}</pre>` : markdown(display)) : ''}
  ${fields.code != null && fields.stdout != null ? commandOutput(fields) : ''}
  ${Array.isArray(files) ? files.map((path) => `<div class="row">${icon('file', 15)}<span>${esc(path)}</span></div>`).join('') : ''}${Object.keys(named).some((k) => k !== 'text') ? jsonPanel('具名输出', named) : ''}
  ${raw && raw !== display ? jsonPanel('原始回复', raw) : ''}${session?.id ? `<small>会话 ${esc(session.id.slice(0, 8))}</small>` : sessionId ? jsonPanel('会话标识', sessionId) : ''}</section>`
  })
  return entries.length
    ? `<div class="stack">${entries.join('')}</div>`
    : empty('file', '暂无成果', '这里会收集与任务相关的展示信息、代理回复和工具输出。')
}

export async function renderDetail(id, tab = 'overview', initial) {
  const data = initial || (await request('tasks/' + id))
  const t = data.card.task
  if (S.page !== 'task' || String(t.id) !== S.id || tab !== (S.tab || 'overview')) return
  const drawer = $('#task')
  const queue = S.style === 'e' ? S.cards.filter((c) => !!c.task.archivedAt === !!t.archivedAt).map(({ task }) =>
    `<a href="#task/${task.id}" class="record-pick" ${t.id === task.id ? 'aria-current="page"' : ''}>
      <span class="row"><span class="card-id">#${task.id}</span>${badge(task.status)}</span><b>${esc(task.title)}</b></a>`
  ).join('') : ''
  const signature = id + tab + S.style + JSON.stringify(data) + queue
  if (drawer.open && S.drawerKey === signature) return
  const scroll = drawer.open && S.drawerKey?.startsWith(id + tab) ? $('#detail-body').scrollTop : 0
  S.drawerKey = signature
  const tabs = [
    ['overview', '任务详情'],
    ['runs', '执行记录 ' + data.runs.length],
    ['results', '成果 ' + data.results.length],
  ]
  if (data.sessions?.length) tabs.push(['sessions', '会话 ' + data.sessions.length])
  if (data.legacy) tabs.push(['legacy', '旧版记录'])
  let content
  if (tab === 'runs')
    content = data.runs.length
      ? `<div class="history-list">${data.runs.map(runRow).join('')}</div>`
      : empty('history', '还没有执行记录')
  else if (tab === 'results') content = results(data)
  else if (tab === 'sessions') content = data.sessions?.length ? sessionsList(data.sessions) : empty('session', '暂无关联会话')
  else if (tab === 'legacy' && data.legacy) {
    const { result, error, events, hasFiles, workspace, ...info } = data.legacy
    const previous = {
      draft: '草稿',
      queued: '旧版排队，未启动',
      running: '旧版执行已中断',
      review: '待验收',
      done: '已完成',
      failed: '已失败',
      stopped: '已停止',
    }
    const estimated =
      info.status === 'done' && !events.some((e) => e.kind === 'status' && e.text === '已验收，任务完成')
    content = `<div class="detail-section stack"><p>升级前状态 ${esc(previous[info.status] || info.status)}</p>
 ${estimated ? '<p class="hint">旧记录未保存验收时间，迁入时按结束或最后更新时间推定。</p>' : ''}
 ${error ? `<p class="warning">${esc(error)}</p>` : ''}${result ? markdown(result) : ''}${jsonPanel('原任务信息', info)}
 ${hasFiles ? `<div><h3>原工作目录</h3><pre class="path">${esc(workspace)}</pre><div id="artifacts"></div></div>` : ''}
 ${eventsList(events)}</div>`
  } else content = overview(data)
  const attrs = `data-id="${t.id}"`
  drawer.innerHTML = `${queue ? `<aside class="detail-queue stack"><h3>${t.archivedAt ? '已归档' : '任务队列'}</h3>${queue}</aside>` : ''}
  <div class="drawer-head">
  <div class="row"><span class="card-id">#${id}</span>${badge(t.status)}${t.archivedAt ? '<small>已归档</small>' : ''}<div class="space"></div>
  ${iconButton('edit', '编辑任务', 'edit', attrs)}${iconButton('delete', '删除任务', 'trash', attrs)}${iconButton('close', '关闭详情', 'close')}</div>
  <h2 id="detail-title">${esc(t.title)}</h2></div>
  <div class="tabs">${tabs.map(([key, text]) => `<a href="#task/${id}/${key}" ${tab === key ? 'aria-current="page"' : ''}>${text}</a>`).join('')}</div>
  <div id="detail-body">${content}</div>
  <div class="drawer-foot row spread wrap">${button('archive', t.archivedAt ? '恢复任务' : '归档任务', 'inbox', 'btn', attrs)}
  ${taskStatus(t)}</div>`
  if (!drawer.open) drawer.showModal()
  $('#detail-body').scrollTop = scroll
  if (queue) $('.detail-queue [aria-current]').scrollIntoView({ block: 'nearest' })
  if (tab === 'legacy' && data.legacy?.hasFiles)
    await filesList({ ...data.legacy, id: t.id, project: data.legacy.hasPatch })
}
