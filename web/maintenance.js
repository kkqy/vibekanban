import {
  $, state as S, actionLink, button, input, option, select, modalForm, confirmAction,
  request, post, toast, navigateOrRefresh,
} from './ui.js'
import { profileOptions } from './fields.js'

const records = {
  events: '事件', runs: '执行', steps: '步骤', logs: '日志', interactions: '交互记录', versions: '蓝图版本',
}
const retained = '过期执行产生的任务记录和成果也会清理，任务、会话、文档版本和回收站保留。未结束或近期有活动的事件链会完整保留。当前生效、最新保存和仍被保留的执行引用的蓝图版本也会保留。'

function historySummary(counts) {
  return Object.entries(records).filter(([key]) => counts[key] > 0)
    .map(([key, name]) => name + ' ' + counts[key].toLocaleString('zh-CN') + ' 条').join('、')
}

function size(bytes) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 ** 2) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1024 ** 2).toFixed(1) + ' MB'
}

function storagePanel(host, retentionDays) {
  host.innerHTML = `<div class="row spread"><h2 id="storage-title">存储与清理</h2>
      ${button('storage-refresh', '刷新', 'refresh', 'text-btn')}</div>
    <div class="storage-stats" aria-live="polite">正在统计…</div>
    <form class="maintenance-line">
      ${input('days', '本次保留天数', retentionDays || '', 'type="number" required min="1" step="1" placeholder="至少 1 天"')}
      <button class="btn" type="submit">预览清理</button>
    </form>
    <small>手动清理适用于所有项目，不会更改自动清理设置。${retained}</small>
    <p class="cleanup-result" role="status"></p>`
  const stats = host.querySelector('.storage-stats')
  const result = host.querySelector('.cleanup-result')
  const form = host.querySelector('form')
  const preview = form.querySelector('[type=submit]')
  function show({ databaseBytes, walBytes, records: total }) {
    stats.innerHTML = `<p class="row wrap"><span>数据库 ${size(databaseBytes)}</span><span>写入日志 ${size(walBytes)}</span></p>
      <dl>${Object.entries(records).map(([key, name]) =>
        `<div><dt>${name}</dt><dd>${total[key].toLocaleString('zh-CN')}</dd></div>`
      ).join('')}</dl>`
  }
  const refresh = host.querySelector('[data-do=storage-refresh]')
  refresh.onclick = async () => {
    refresh.disabled = true
    try {
      show(await request('storage?days=0'))
    } catch (err) {
      stats.textContent = err.message
    } finally {
      refresh.disabled = false
    }
  }
  refresh.onclick()
  form.oninput = () => { result.textContent = '' }
  form.onsubmit = async (e) => {
    e.preventDefault()
    const days = Number(form.elements.days.value)
    preview.disabled = true
    result.textContent = '正在统计可清理的记录…'
    try {
      const stats = await request('storage?days=' + days)
      show(stats)
      const items = historySummary(stats.eligible)
      result.textContent = items ? '预计清理' + items : '没有符合条件的历史记录。'
      if (!items || !form.isConnected) return
      if (!await confirmAction(
        '清理所有项目的历史记录？',
        `保留最近 ${days} 天。预计删除${items}。${retained}清理后无法撤销。`,
        '确认清理'
      )) return
      const cleaned = await post('storage/cleanup', { days })
      show(cleaned)
      const removed = historySummary(cleaned.removed)
      result.textContent = removed ? '已清理' + removed + '。释放的空间可供数据库继续使用。' : '没有需要清理的记录。'
    } catch (err) {
      result.textContent = err.message
    } finally {
      preview.disabled = false
    }
  }
}

export function backupSummary(backup, projects) {
  if (backup?.format !== 1 || typeof backup.project?.name !== 'string' || !backup.project.name.trim() ||
      ![backup.tasks, backup.blueprints, backup.operations, backup.types, backup.project.commands].every(Array.isArray))
    throw new Error('备份格式不支持或内容不完整，请选择项目导出的 JSON 文件。')
  const name = backup.project.name
  const names = new Set(projects.map((p) => p.name.toLowerCase()))
  let suggestion = name
  for (let n = 2; names.has(suggestion.toLowerCase()); n++) suggestion = name + '-' + n
  const docs = backup.documents?.length ? backup.documents.length + ' 篇文档、' : ''
  return `「${name}」含 ${backup.tasks.length} 个任务、${docs}${backup.blueprints.length} 张蓝图、${backup.operations.length} 个操作、${backup.types.length} 个类型和 ${backup.project.commands.length} 条项目命令。` +
    (suggestion === name ? '' : `名称已占用，建议使用「${suggestion}」。`)
}

function restoreForm() {
  let backup
  let missing
  const form = modalForm('从备份恢复项目',
    input('file', '项目备份文件', '', 'type="file" accept=".json,application/json" required') +
    '<p class="restore-summary" role="status"></p>' +
    '<div class="restore-profiles stack"></div>' +
    input('name', '新项目名称', '', 'placeholder="留空沿用备份名称，重名时自动编号"') +
    input('path', '已有项目目录', '', 'spellcheck="false" placeholder="留空自动创建空目录"',
      '可填写服务端已有且未关联项目的目录。备份不包含代码文件。') +
    '<small>恢复会创建新项目，所有蓝图默认停用。备份引用的代理配置、扩展和供应商需在当前看板中可用，密钥需单独配置。</small>',
    '恢复为新项目',
    async (data) => {
      const body = { backup, name: data.get('name').trim(), path: data.get('path').trim() }
      if (missing.size)
        body.profileBindings = Object.fromEntries([...missing].map((id) => [id, data.get('profile-' + id)]))
      const project = await post('projects/restore', body)
      localStorage.setItem('vk-project', project.id)
      S.search = ''
      S.archived = false
      $('#modal').close()
      navigateOrRefresh('board')
      toast('已恢复到「' + project.name + '」，蓝图已停用')
    }, 'editor')
  const summary = form.querySelector('.restore-summary')
  const profiles = form.querySelector('.restore-profiles')
  const submit = form.querySelector('[type=submit]')
  const error = form.querySelector('.form-error')
  submit.disabled = true
  form.elements.file.onchange = async ({ target }) => {
    const file = target.files[0]
    error.textContent = summary.textContent = ''
    profiles.innerHTML = ''
    submit.disabled = true
    if (!file) return
    try {
      const parsed = JSON.parse(await file.text())
      summary.textContent = backupSummary(parsed, S.projects)
      backup = parsed
      const defaultId = backup.project.defaultProfileId
      missing = new Set(Object.keys(backup.profileNames || {}))
      if (defaultId) missing.add(defaultId)
      for (const profile of S.profiles) missing.delete(profile.id)
      if (missing.size) {
        const choices = profileOptions()
        if (!choices) {
          profiles.innerHTML = '<p>当前看板没有可选的代理配置。请先在代理中心新建配置，再回来选择备份文件。</p>' +
            actionLink('agents', '前往代理中心', 'robot')
          return
        }
        profiles.innerHTML = '<p>备份中的以下代理配置在当前看板不可用。请逐一选择替代配置。</p>' +
          [...missing].map((id) => {
            const name = backup.profileNames?.[id]
            const label = id === defaultId ? '项目默认代理' + (name ? '（' + name + '）' : '') : name
            return select('profile-' + id, label, option('', '请选择代理配置') + choices, 'required')
          }).join('')
      }
      submit.disabled = false
    } catch (err) {
      error.textContent = err instanceof SyntaxError ? '无法读取备份，请选择有效的 JSON 文件。' : err.message
    }
  }
}

export function renderMaintenance(storage, backup, retentionDays) {
  if (storage.dataset.retention !== String(retentionDays)) {
    storage.dataset.retention = retentionDays
    storagePanel(storage, retentionDays)
  }
  const snapshot = JSON.stringify(S.projects.map(({ id, name }) => [id, name]))
  if (backup.dataset.snapshot === snapshot) return
  backup.dataset.snapshot = snapshot
  const projectId = backup.querySelector('select')?.value || S.project?.id
  backup.innerHTML = `<h2 id="backup-title">项目备份与恢复</h2>
    <p class="hint">备份包含项目设置、命令、任务（含归档）、文档（含历史版本、回收站及任务关联）、操作、类型和每张蓝图的最新保存版。</p>
    ${S.projects.length ? `<div class="maintenance-line">
      ${select('backupProject', '备份项目', S.projects.map((p) => option(p.id, p.name, projectId)).join(''))}
      ${button('backup-download', '下载备份', 'download')}</div>` : ''}
    <small>不含项目文件、执行历史、会话或系统密钥。任务正文和命令参数会原样保存，请妥善保管文件。</small>
    <div class="actions">${button('backup-restore', '从备份恢复', 'upload')}</div>`
  backup.querySelector('[data-do=backup-restore]').onclick = restoreForm
  const download = backup.querySelector('[data-do=backup-download]')
  if (download) download.onclick = async () => {
    const id = backup.querySelector('select').value
    download.disabled = true
    try {
      const data = await request('projects/' + id + '/backup')
      const link = document.createElement('a')
      link.href = URL.createObjectURL(new Blob([JSON.stringify(data)], { type: 'application/json' }))
      link.download = data.project.name + '-项目备份.json'
      link.click()
      URL.revokeObjectURL(link.href)
    } catch (err) {
      toast(err.message, true)
    } finally {
      download.disabled = false
    }
  }
}
