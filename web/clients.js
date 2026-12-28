import {
  $, state as S, esc, api, button, option, input, modalForm, byID, post, changed, confirmAction, toast,
} from './ui.js'

const verbs = {install: '安装', update: '更新', reinstall: '重装', uninstall: '卸载'}

export function clientInstall(a) {
  const attrs = `data-agent="${a.id}"`
  const job = a.installation
  const working = ['queued', 'running'].includes(job?.status)
  const custom = byID(a.launches.items, a.launches.activeId)?.executable
  const source = custom ? '指定程序' : a.managed ? '看板安装' : '系统程序'
  const path = a.problem || (a.executable ? source + ' · ' + a.executable : '可在这里安装，或在启动方案中指定程序路径。')
  let status = '', actions = ''
  if (working) {
    status = job.status === 'queued' ? '排队中' : '正在' + verbs[job.action]
    if (job.action !== 'uninstall') actions = button('client-cancel', '取消', '', 'btn compact', attrs)
  } else {
    if (job?.status === 'completed' && job.action === 'uninstall') status = '已卸载'
    if (job?.status === 'failed' || job?.status === 'canceled') {
      status = verbs[job.action] + (job.status === 'failed' ? '失败' : '已取消')
      actions = button('client-retry', '重试', 'refresh', 'btn compact', attrs)
    } else if (!a.managed && !a.executable) {
      actions = button('client-install', '安装最新版', 'download', 'btn compact primary', attrs)
    }
    actions += button('client-versions', a.managed ? '管理版本' : a.executable ? '检查版本' : '指定版本', '', 'btn compact', attrs)
  }
  return `<div class="client-install">
    <div class="row spread">
      <div class="row wrap" role="status">
        ${a.managed ? `<strong>v${esc(a.managed.version)}</strong>` : !status ? `<span>${esc(a.package)}</span>` : ''}
        ${status ? `<span class="${job.status === 'failed' ? 'danger-text' : ''}">${status}</span>` : ''}
      </div>
      <div class="actions wrap">${actions}</div>
    </div>
    ${working ? `<progress aria-label="${esc(a.name)} ${status}"></progress>
      <small>${esc(job.logs.at(-1) || '操作在后台执行，可以离开此页。')}</small>` : ''}
    ${job?.problem ? `<div class="form-error" role="alert">${esc(job.problem)}${a.managed && job.action !== 'uninstall' ? '。已保留原版本。' : ''}</div>` : ''}
    <div class="client-path">${esc(path)}</div>
    ${custom && a.managed ? '<small>启动方案指定了程序路径。清空路径后将使用看板安装的版本。</small>' : ''}
    ${job?.logs.length ? `<details class="install-log" data-agent="${a.id}"><summary>安装日志</summary><pre>${esc(job.logs.join('\n'))}</pre></details>` : ''}
  </div>`
}

async function install(id, action, version = '') {
  await post(`providers/${id}/install`, {action, version})
  changed()
}

async function versions(a) {
  const managed = a.managed
  const form = modalForm(a.name + ' · 版本管理',
    `<div class="client-versions">
      <p>${managed ? '看板已安装 v' + esc(managed.version) : '将安装到看板的数据目录，保留系统中的程序。'}</p>
      <small>${esc(a.package)} · npm</small>
      <div id="version-state" role="status">正在检查版本…</div>
    </div>` +
    input('version', '安装版本', '', 'list="client-releases" pattern="[0-9]+[.][0-9]+[.][0-9]+" autocomplete="off" placeholder="最新版"',
      '可从列表选择或输入完整版本号。留空使用最新版。') +
    `<datalist id="client-releases"></datalist>
    <small>首次安装如缺少 Node.js 和 npm，将自动下载独立运行环境。安装完成后，新调用会优先使用看板安装的版本，启动方案指定的程序路径不变。</small>` +
    (managed ? `<div class="row spread wrap version-actions">
      ${button('client-reinstall', '重装当前版本', 'refresh', 'btn compact', `data-agent="${a.id}"`)}
      ${button('client-uninstall', '卸载', 'trash', 'btn compact red', `data-agent="${a.id}"`)}
    </div>` : ''),
    managed ? '更新' : '安装', (data) => install(a.id, managed ? 'update' : 'install', data.get('version')))
  const controller = new AbortController()
  $('#modal').addEventListener('close', () => controller.abort(), {once:true})
  const status = form.querySelector('#version-state')
  try {
    const info = await api(`v1/providers/${a.id}/versions`, 'POST', null, controller.signal)
    const current = !managed && info.current ? '当前 v' + info.current : ''
    const latest = info.latest && (info.current === info.latest ? '已是最新版' : '最新版本 v' + info.latest)
    status.textContent = [current, latest, info.problem].filter(Boolean).join(' · ')
    form.querySelector('#client-releases').innerHTML = info.versions.map((v) => option(v, v)).join('')
  } catch (err) {
    if (!controller.signal.aborted) status.textContent = '版本检查失败，可直接输入版本号。' + err.message
  }
}

export const clientActions = {
  'client-install': ({agent}) => install(agent, 'install'),
  'client-versions': ({agent}) => versions(byID(S.providers, agent)),
  'client-reinstall': async ({agent}) => {
    await install(agent, 'reinstall')
    $('#modal').close()
  },
  'client-uninstall': async ({agent}) => {
    const a = byID(S.providers, agent)
    if (!await confirmAction('卸载 ' + a.name + '？',
      '将删除看板安装的 v' + a.managed.version + ' 并取消自动安装。系统程序、登录信息和代理配置会保留。', '卸载')) return
    await install(agent, 'uninstall')
    $('#modal').close()
  },
  'client-retry': ({agent}) => {
    const {action, version} = byID(S.providers, agent).installation
    return install(agent, action, version)
  },
  'client-cancel': async ({agent}) => {
    await post(`providers/${agent}/install/cancel`)
    toast('已请求取消')
    changed()
  },
}
