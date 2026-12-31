import { request, post, esc, modalForm, changed, confirmAction } from '../ui.js'

// 删除行用旧行号，新增行用新行号。
export function reviewLines(diff, editable) {
  let file = '',
    before = 0,
    after = 0,
    hunk = false
  return diff
    .split('\n')
    .map((line) => {
      const header = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)/)
      if (line.startsWith('diff --git ')) {
        hunk = false
        file = ''
      }
      if (!hunk && (line.startsWith('--- a/') || line.startsWith('+++ b/')))
        file = line.slice(6).replace(/\t$/, '')
      if (header) {
        before = Number(header[1])
        after = Number(header[2])
        hunk = true
      }
      const code = hunk && !header && /^[+ -]/.test(line)
      const add = code && line.startsWith('+'),
        del = code && line.startsWith('-')
      const left = code && !add ? before++ : ''
      const right = code && !del ? after++ : ''
      const location = file + ':' + (del ? '原' + left : right)
      const label = `<small>${left}</small><small>${right}</small><code>${esc(line)}</code>`
      const style = 'workspace-line ' + (add ? 'insert' : del ? 'remove' : code ? '' : 'meta')
      return code && editable
        ? `<button type="button" class="${style}" data-location="${esc(location)}" title="添加行意见">${label}</button>`
        : `<div class="${style}">${label}</div>`
    })
    .join('')
}

function filesSummary(data) {
  return `${data.files?.length ? `<details data-section="files"><summary>改动文件（${data.files.length}）</summary><pre class="path">${esc(data.files.join('\n'))}</pre></details>` : ''}
    ${data.commits ? `<details data-section="commits"><summary>提交记录</summary><pre class="path">${esc(data.commits)}</pre></details>` : ''}`
}

export function workspaceChanges(id, previous = false) {
  return request('tasks/' + id + '/workspace' + (previous ? '?previous=true' : ''))
}

export function workspacePanel(data, editable = false, previous = false) {
  return `<div class="stack"><div class="row wrap"><b>${esc(data.branch)}</b> → ${esc(data.target)}</div>
    ${!editable ? `<details data-section="directory"><summary>工作区目录</summary><pre class="path">${esc(data.directory)}</pre></details>` : ''}
    ${data.merged ? '<p>已合并 · ' + esc(data.merged.slice(0, 10)) + '</p>' : ''}
    ${data.review ? '<small>验收版本 ' + esc(data.review.slice(0, 10)) + (data.requestId ? ' · 本次验收只包含这个版本的改动' : '') + '</small>' : ''}
    ${data.tests || data.report ? `<details data-section="tests"><summary>测试与独立审查</summary><pre class="path">${esc(data.tests)}\n${esc(data.report)}</pre></details>` : ''}
    <div class="stack" data-files>
    ${filesSummary(data)}
    </div>
    ${data.untracked ? `<details data-section="untracked"><summary>${data.requestId ? '提交前未跟踪文件' : '未跟踪文件'}</summary><pre class="path">${esc(data.untracked)}</pre></details>` : ''}
    ${data.previous ? `<label><input type="checkbox" data-previous ${previous ? 'checked' : ''}> 只看上次验收后的修改</label>` : ''}
    ${editable ? '<small>点击代码行，将位置添加到修改意见。</small>' : ''}
    <div class="workspace-patch" data-patch>${data.diff ? reviewLines(data.diff, editable) : '没有差异'}</div></div>`
}

export function bindDiff(host, data, feedback) {
  const toggle = host.querySelector('[data-previous]')
  const patch = host.querySelector('[data-patch]')
  if (toggle)
    toggle.onchange = async () => {
      toggle.disabled = true
      try {
        const view = await workspaceChanges(data.taskId, toggle.checked)
        host.querySelector('[data-files]').innerHTML = filesSummary(view)
        patch.innerHTML = view.diff ? reviewLines(view.diff, !!feedback) : '没有差异'
      } catch (error) {
        patch.textContent = error.message
      } finally {
        toggle.disabled = false
      }
    }
  if (feedback)
    patch.onclick = (e) => {
      const target = e.target.closest('[data-location]')
      if (!target) return
      feedback.value += (feedback.value ? '\n' : '') + target.dataset.location + ' '
      feedback.focus()
    }
}

export async function reviewWorkspace(q) {
  const data = await workspaceChanges(q.taskId)
  if (q.id !== data.requestId || q.commit !== data.review) throw new Error('此版本的验收已经结束')
  const form = modalForm(
    '验收任务 #' + q.taskId,
    `<p>${esc(q.prompt)}</p>
      ${workspacePanel(data, true)}
      <label>修改意见<textarea rows="3" name="feedback"></textarea></label>
      <label>验收结果<select name="decision" required><option value="">请选择</option><option value="revise">退回修改</option><option value="accept">接受并继续合并</option></select></label>`,
    '提交验收结果',
    async (fields) => {
      await post('requests/' + q.id + '/answer', { action: 'submit', values: Object.fromEntries(fields) })
      changed(q.projectId)
    },
    'wide'
  )
  bindDiff(form, data, form.elements.feedback)
}

export async function removeWorkspace({ id }) {
  if (
    !(await confirmAction('移除已合并工作区？', '将删除独立工作目录。已合并的提交和任务分支保留。', '移除工作区'))
  )
    return
  await request('tasks/' + id + '/workspace', 'DELETE')
  location.hash = 'task/' + id
  changed()
}
