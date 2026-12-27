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
  actionLink,
  stages,
  option,
  jsonText,
} from './ui.js'
import { requestButton, operationButtons } from './board.js'
import MarkdownIt from './vendor/markdown.js'

const md = new MarkdownIt({ html: false, breaks: true })
export function markdown(value) {
  return `<div class="markdown">${md.render(String(value ?? ''))}</div>`
}
export function jsonPanel(title, value, open = false) {
  return `<details class="values" ${open ? 'open' : ''}><summary>${esc(title)}</summary><pre class="path">${jsonText(value)}</pre></details>`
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
      ${
        diff
          ? `<h3>与 ${esc(t.baseCommit.slice(0, 8))} 的差异</h3><pre class="diff">${diff
              .split('\n')
              .map((line) => {
                const type = line.startsWith('+')
                  ? 'plus'
                  : line.startsWith('-')
                    ? 'minus'
                    : line.startsWith('@@')
                      ? 'range'
                      : ''
                return `<span class="${type}">${esc(line)}</span>`
              })
              .join('\n')}</pre>`
          : ''
      }`
  } catch (err) {
    host.innerHTML = `<p class="warning">${esc(err.message)}</p>`
  }
}

function overview({ card: { task: t, requestIds, activeRuns }, runs }) {
  return `<div class="stack detail-section">
 ${requestIds.map((id) => requestButton(id, byID(S.requests, id)?.prompt || '待回答')).join('')}
 <dl><dt>当前项目</dt><dd>${esc(S.project.name)}</dd>
 <dt>创建时间</dt><dd>${date(t.createdAt)}</dd>
 <dt>最近更新</dt><dd>${date(t.updatedAt)}</dd>
 ${t.completedAt ? `<dt>完成时间</dt><dd>${date(t.completedAt)}</dd>` : ''}
 ${t.archivedAt ? `<dt>归档时间</dt><dd>${date(t.archivedAt)}</dd>` : ''}</dl>
 <div><h3>任务内容</h3>${t.content ? markdown(t.content) : '<p class="hint">还没有补充说明</p>'}</div>
 ${operationButtons(t.id)}
 ${
   runs.length
     ? `<div><h3>${activeRuns.length ? '正在处理' : '最近一次执行'}</h3>
 <div class="history-list">${(activeRuns.length ? activeRuns : runs.slice(0, 1)).map(runRow).join('')}</div></div>`
     : ''
 }
 </div>`
}

function results(data) {
  const entries = data.results.map((item) => {
    const r = byID(data.runs, item.runId)
    const { raw, sessionId, ...fields } = item.outputs || {}
    const display = fields.text ?? fields.report ?? raw
    return `<section class="panel output">
  <div class="row spread">${actionLink('run/' + item.runId + '/' + item.stepId, graphName(r.blueprintId) + ' · 步骤 ' + item.stepId, 'network', 'text-btn')}<time>${date(item.finishedAt)}</time></div>
  ${display ? markdown(display) : ''}${Object.keys(fields).some((k) => k !== 'text') ? jsonPanel('具名输出', fields) : ''}
  ${raw && raw !== display ? jsonPanel('原始回复', raw) : ''}${sessionId ? jsonPanel('会话标识', sessionId) : ''}</section>`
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
  const signature = id + tab + JSON.stringify(data)
  if (drawer.open && S.drawerKey === signature) return
  const scroll = drawer.open && S.drawerKey?.startsWith(id + tab) ? $('#detail-body').scrollTop : 0
  S.drawerKey = signature
  const tabs = [
    ['overview', '任务详情'],
    ['runs', '执行记录 ' + data.runs.length],
    ['results', '成果 ' + data.results.length],
  ]
  if (data.legacy) tabs.push(['legacy', '旧版记录'])
  let content
  if (tab === 'runs')
    content = data.runs.length
      ? `<div class="history-list">${data.runs.map(runRow).join('')}</div>`
      : empty('history', '还没有执行记录')
  else if (tab === 'results') content = results(data)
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
    content = `<div class="detail-section stack"><p>升级前 · ${esc(previous[info.status] || info.status)}</p>
 ${estimated ? '<p class="hint">旧记录未保存验收时间，迁入时按结束或最后更新时间推定。</p>' : ''}
 ${error ? `<p class="warning">${esc(error)}</p>` : ''}${result ? markdown(result) : ''}${jsonPanel('原任务信息', info)}
 ${hasFiles ? `<div><h3>原工作目录</h3><pre class="path">${esc(workspace)}</pre><div id="artifacts"></div></div>` : ''}
 ${eventsList(events)}</div>`
  } else content = overview(data)
  const attrs = `data-id="${t.id}"`
  drawer.innerHTML = `<div class="drawer-head">
  <div class="row"><span class="card-id">VK-${id}</span>${badge(t.status)}${t.archivedAt ? '<small>已归档</small>' : ''}<div class="space"></div>
  ${iconButton('edit', '编辑任务', 'edit', attrs)}${iconButton('delete', '删除任务', 'trash', attrs)}${iconButton('close', '关闭详情', 'close')}</div>
  <h2 id="detail-title">${esc(t.title)}</h2></div>
  <div class="tabs">${tabs.map(([key, text]) => `<a href="#task/${id}/${key}" ${tab === key ? 'aria-current="page"' : ''}>${text}</a>`).join('')}</div>
  <div id="detail-body">${content}</div>
  <div class="drawer-foot row spread">${button('archive', t.archivedAt ? '恢复任务' : '归档任务', 'inbox', 'btn', attrs)}
  <label class="row status-picker">任务状态<select data-status-id="${id}">${stages.map((c) => option(c.id, c.title, t.status)).join('')}</select></label>
  </div>`
  if (!drawer.open) drawer.showModal()
  $('#detail-body').scrollTop = scroll
  if (tab === 'legacy' && data.legacy?.hasFiles)
    await filesList({ ...data.legacy, id: t.id, project: data.legacy.hasPatch })
}
