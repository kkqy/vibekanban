import { icon } from './icons.js'
import {
  state,
  $,
  esc,
  button,
  iconButton,
  agentName,
  agentMark,
  date,
  stamp,
  duration,
  api,
  badge,
  priority,
  empty,
} from './ui.js'

const tabs = [
  ['overview', '任务详情'],
  ['events', '执行记录'],
  ['files', '文件与改动'],
]
function overview(t) {
  const crew = t.workers?.length ? `<dt>子代理</dt><dd>${t.workers.map(agentName).join('、')}</dd>` : ''
  const selected = t.extensions?.length
    ? `<dt>扩展</dt><dd>${t.extensions.map((id) => esc(id.slice(id.indexOf(':') + 1))).join('、')}</dd>`
    : ''
  return `<div class="detail-section">
    ${t.status === 'running' ? `<div class="notice running row"><span class="spinner"></span>${esc(t.phase)}<div class="space"></div><time data-start="${t.started}">${duration(t.started)}</time></div>` : ''}
    ${t.error ? `<div class="notice warning"><b>未能完成任务</b><pre>${esc(t.error)}</pre></div>` : ''}
    <dl><dt>${crew ? '主代理' : '执行代理'}</dt><dd>${agentMark(t.agent)}${esc(agentName(t.agent))} ${esc(t.model)}</dd>
      ${crew}<dt>优先级</dt><dd>${priority(t.priority)}</dd>
      <dt>项目</dt><dd>${esc(t.project || '独立任务')}</dd>
      ${selected}<dt>创建于</dt><dd>${date(t.created)}</dd>
      <dt>验收方式</dt><dd>${t.autoComplete ? '成功后自动完成' : '人工验收'}</dd>
      ${t.attempt ? `<dt>执行次数</dt><dd>${t.attempt}${t.finished ? `<span class="muted">上次耗时 ${duration(t.started, t.finished)}</span>` : ''}</dd>` : ''}
    </dl>
    ${t.description ? `<h3>需求说明</h3><div class="prose">${esc(t.description)}</div>` : ''}
    ${t.feedback ? `<h3>补充要求</h3><div class="prose">${esc(t.feedback)}</div>` : ''}
    ${
      t.result
        ? `<div class="row spread result-head"><h3>${['done', 'review'].includes(t.status) ? '执行结果' : '上次执行结果'}</h3>
      ${iconButton('copy', '复制结果', 'copy', 'data-copy="result"')}</div><div class="result prose">${esc(t.result)}</div>`
        : ''
    }
  </div>`
}
function eventsList(events) {
  return `<div class="timeline">${events
    .map(
      (e) => `<div class="event ${e.kind}">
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
          ? `<h3>与 ${t.baseCommit.slice(0, 8)} 的差异</h3><pre class="diff">${diff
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
function actions(t) {
  const action = (key, text, name, style = '') => button(key, text, name, 'btn ' + style, `data-id="${t.id}"`)
  switch (t.status) {
    case 'queued':
      return action('stop', '取消排队', 'pause')
    case 'running':
      return action('stop', '停止执行', 'stop', 'red')
    case 'review':
      return action('start', '继续执行', 'refresh') + action('done', '确认完成', 'check', 'primary')
    case 'done':
      return action('review', '重新打开', 'refresh')
    case 'draft':
      return action('start', '开始执行', 'play', 'primary')
    default:
      return action('start', t.status === 'failed' ? '重试' : '继续执行', 'refresh', 'primary')
  }
}

export async function renderDetail(id, tab, force = false) {
  const data = await api('tasks/' + id)
  if (id !== state.taskID || tab !== state.tab) return
  const { task: t, events } = data
  const drawer = $('#task')
  const old = state.task
  state.task = t
  if (!force && drawer.open && old?.updated === t.updated && old.id === id) {
    if (tab === 'events' && state.lastEvent !== events[0]?.id)
      $('#detail-body').innerHTML = eventsList(events)
    state.lastEvent = events[0]?.id
    return
  }
  const oldValue = old?.id === id && $('#feedback')?.value
  const focus = document.activeElement?.id === 'feedback'
  const scroll = !force && $('#detail-body')?.scrollTop
  state.lastEvent = events[0]?.id
  drawer.innerHTML = `<div class="drawer-head">
      <div class="row"><span class="card-id">VK-${t.id}</span>${badge(t)}<div class="space"></div>
      ${t.status !== 'running' ? iconButton('edit', '编辑任务', 'edit') + iconButton('delete', '删除任务', 'trash') : ''}
      ${iconButton('close', '关闭详情', 'close')}</div>
      <h2 id="detail-title">${esc(t.title)}</h2>
    </div>
    <div class="tabs">${tabs.map(([key, text]) => `<button data-do="tab" data-tab="${key}" aria-pressed="${tab === key}">${text}</button>`).join('')}</div>
    <div id="detail-body">${
      tab === 'events'
        ? eventsList(events)
        : tab === 'files'
          ? t.workspace
            ? `<div class="detail-section"><div class="row spread"><h3>工作目录</h3>${iconButton('copy', '复制路径', 'copy', 'data-copy="workspace"')}</div>
        <pre class="path">${esc(t.workspace)}</pre>
        ${t.project ? '<p class="hint">验收不会合并代码。可以下载补丁，也可以在工作目录中处理变更。</p>' : ''}
        <div id="artifacts"><div class="loading"><span class="spinner"></span>正在读取…</div></div></div>`
            : empty('folder', '暂无工作区', '任务开始后会生成独立的工作目录。')
          : overview(t)
    }</div>
    <div class="drawer-foot">
      ${['review', 'stopped', 'failed'].includes(t.status) ? `<textarea id="feedback" aria-label="补充要求" rows="2" placeholder="补充要求后可让代理继续执行（选填）">${esc(oldValue || '')}</textarea>` : ''}
      <div class="row"><span class="muted">${t.status === 'running' && tab !== 'events' ? button('tab', '查看执行记录', 'terminal', 'text-btn', 'data-tab="events"') : ''}</span>
      <div class="space"></div>${actions(t)}</div>
    </div>`
  if (!drawer.open) drawer.showModal()
  if (scroll) $('#detail-body').scrollTop = scroll
  if (focus && $('#feedback')) $('#feedback').focus()
  if (tab === 'files' && t.workspace) await filesList(t)
}
