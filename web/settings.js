import {
  $, state as S, moduleEnabled, esc, button, iconButton, actionLink, input, option, select,
  modalForm, confirmAction, request, changed, toast,
} from './ui.js'
import { renderMaintenance } from './maintenance.js'
import { appearancePanel, selectAppearance } from './appearance.js'
import { renderApps } from './access.js'
import { renderModules, moduleActions } from './modules.js'

export function renderSettings(main, settings, keys, apps, modules) {
  if (!$('#runtime-settings')) {
    main.innerHTML = `<div class="page-title"><h1>系统设置</h1><span id="settings-client"></span></div>
      <div class="settings-tabs" role="group" aria-label="设置分类">
        <button type="button" aria-pressed="true" aria-controls="settings-look">外观</button>
        <button type="button" aria-pressed="false" aria-controls="settings-runtime">运行与密钥</button>
        <button type="button" aria-pressed="false" aria-controls="settings-modules">模块管理</button>
        <button type="button" aria-pressed="false" aria-controls="settings-apps">外部应用</button>
        <button type="button" aria-pressed="false" aria-controls="settings-data">存储与备份</button>
      </div>
      <div id="settings-look">${appearancePanel(S)}</div>
      <div id="settings-modules" class="stack" hidden></div>
      <div id="settings-apps" class="stack" hidden></div>
      <div id="settings-runtime" hidden>
      <p class="subtitle">运行设置适用于所有项目。保存后立即生效，进行中的调用沿用原设置。</p>
      <div class="settings-grid">
        <form class="panel form-body" id="runtime-settings" aria-labelledby="runtime-title"></form>
        <section class="panel form-body" aria-labelledby="keys-title">
          <div class="row spread"><h2 id="keys-title">密钥</h2>${button('key-edit', '添加密钥', 'plus', 'btn compact')}</div>
          <p class="muted">客户端、供应商和 MCP 可以按名称引用。这里保存的密钥优先于同名环境变量。</p>
          <ul id="key-list"></ul>
          <small>密钥单独保存在服务端数据目录，文件未加密。保存后无法查看原值。</small>
        </section>
      </div></div>
      <div class="settings-grid" id="settings-data" hidden>
        <section class="panel form-body" id="storage" aria-labelledby="storage-title"></section>
        <section class="panel form-body" id="backup" aria-labelledby="backup-title"></section>
      </div>`
    main.querySelector('#format-on-save').onchange = e => selectAppearance(S, 'formatOnSave', e.target.checked)
    const tabs = main.querySelectorAll('.settings-tabs button')
    for (const tab of tabs) tab.onclick = () => {
      for (const button of tabs) {
        button.setAttribute('aria-pressed', String(button === tab))
        document.getElementById(button.getAttribute('aria-controls')).hidden = button !== tab
      }
    }
  }
  const agents = moduleEnabled('agent')
  $('[aria-controls="settings-runtime"]').textContent = agents ? '运行与密钥' : '运行设置'
  $('#key-list').closest('section').hidden = !agents
  $('#settings-client').innerHTML = agents ? actionLink('agents/clients', '管理客户端', 'terminal', 'btn compact') : ''
  if (apps) renderApps($('#settings-apps'), apps)
  if (modules) renderModules($('#settings-modules'), modules)
  renderMaintenance($('#storage'), $('#backup'), settings.retentionDays)
  const list = $('#key-list')
  const references = JSON.stringify(S.suppliers.map((s) => [s.keyEnv, s.name]))
  if (list.dataset.snapshot !== JSON.stringify(keys) || list.dataset.references !== references) {
    list.dataset.snapshot = JSON.stringify(keys)
    list.dataset.references = references
    list.innerHTML = keys.map(({name, saved, environment}) => {
      const label = saved ? '已保存' : environment ? '来自环境变量' : '未配置'
      const client = S.providers.find((p) => p.keyName === name)
      const uses = [client?.name, ...S.suppliers.filter((s) => s.keyEnv === name).map((s) => s.name)].filter(Boolean)
      const attrs = `data-name="${esc(name)}"`
      return `<li><div><code>${esc(name)}</code>
        ${uses.length ? `<small>${esc(uses.join('、'))}</small>` : ''}
        <small class="${saved || environment ? 'configured' : ''}">${label}</small></div>
        <div class="actions">
          ${saved ? iconButton('key-clear', '清除 ' + name, 'trash', attrs + ` data-fallback="${environment}"`) : ''}
          ${button('key-edit', saved ? '更新' : '配置', '', 'btn compact', attrs + ` aria-label="${saved ? '更新' : '配置'} ${esc(name)}"`)}
        </div></li>`
    }).join('')
  }

  const form = $('#runtime-settings')
  // 模块切换时保留其他运行设置的草稿。
  if (form.dataset.dirty) {
    const group = form.querySelector('fieldset')
    group.hidden = group.disabled = !agents
    return
  }
  const snapshot = JSON.stringify([settings, agents])
  if (form.dataset.snapshot === snapshot) return
  form.dataset.snapshot = snapshot
  form.innerHTML = `<h2 id="runtime-title">运行设置</h2>
    <fieldset class="stack" ${agents ? '' : 'hidden disabled'}><div class="two-col">
      ${select('defaultAgent', '新项目默认客户端', option('', '自动选择可用客户端', settings.defaultAgent) +
        S.providers.map((a) => option(a.id, a.name, settings.defaultAgent)).join(''))}
      ${input('concurrency', '代理并发上限', settings.concurrency, 'type="number" min="1" step="1" required', '所有项目共用的调用名额')}
    </div>
    ${input('importDir', '扩展导入目录', settings.importDir, 'required spellcheck="false"', '在服务端此目录下扫描 MCP 和 Skills。使用 Docker 时填写容器内路径。')}
    </fieldset>
    <div class="two-col">
      ${input('chainLimit', '每条事件链的执行上限', settings.chainLimit || 100, 'type="number" min="0" step="1" required', '上下游和并行执行共用额度，重试不重复计数。填 0 使用默认值 100。')}
      ${input('retentionDays', '历史保留天数', settings.retentionDays, 'type="number" min="0" step="1" required', '填 0 关闭自动清理。填正数后，服务启动时及之后每 24 小时清理一次。过期执行产生的任务记录和成果也会删除，任务和会话保留。')}
    </div>
    ${input('projectsDir', '默认项目目录', settings.projectsDir, 'required spellcheck="false"', '新建和克隆项目的默认位置，已有项目不会移动。')}
    ${input('timeout', '单次调用时限', settings.timeout, 'required spellcheck="false"', '用于蓝图外部调用和模块查询，例如 30m 或 2h')}
    <div class="form-error" role="alert"></div>
    <div class="actions"><button class="btn primary" type="submit">保存设置</button><button class="btn" type="reset">撤销更改</button></div>`
  form.oninput = () => { form.dataset.dirty = 'true' }
  form.onreset = () => {
    delete form.dataset.dirty
    form.querySelector('.form-error').textContent = ''
    changed()
  }
  form.onsubmit = async (event) => {
    event.preventDefault()
    const data = new FormData(form)
    const error = form.querySelector('.form-error')
    const save = form.querySelector('[type=submit]')
    save.disabled = true
    error.textContent = ''
    try {
      const result = await request('settings', 'PUT', {
        defaultAgent: settings.defaultAgent,
        importDir: settings.importDir,
        ...Object.fromEntries(data),
        concurrency: Number(data.get('concurrency') ?? settings.concurrency),
        chainLimit: Number(data.get('chainLimit')),
        retentionDays: Number(data.get('retentionDays')),
      })
      delete form.dataset.dirty
      delete form.dataset.snapshot
      if (form.isConnected) renderSettings(main, result, JSON.parse(list.dataset.snapshot))
      toast('已保存运行设置')
      changed()
    } catch (err) {
      error.textContent = err.message
    } finally {
      save.disabled = false
    }
  }
}

export const settingsActions = {
  ...moduleActions,
  'key-edit': ({name}) => {
    const form = modalForm(name ? '设置密钥' : '添加密钥',
      input('name', '密钥名称', name, `required pattern="[A-Za-z_][A-Za-z_0-9]*" placeholder="TEAM_API_KEY" spellcheck="false" ${name ? 'readonly' : 'autofocus'}`) +
      input('value', '新密钥', '', `required type="password" autocomplete="new-password" ${name ? 'autofocus' : ''}`,
        '保存后会覆盖同名密钥，原值不会显示。文件在服务端单独保存，未加密。'),
      '保存密钥', async (data) => {
        await request('settings/keys/' + encodeURIComponent(data.get('name')), 'PUT', {value:data.get('value')})
        $('#modal').close()
        changed()
        toast('已保存密钥')
      },'small')
    $('#modal').addEventListener('close', () => form.reset(), {once:true})
  },
  'key-clear': async ({name, fallback}) => {
    const effect = fallback === 'true' ? '后续调用将使用同名环境变量。' : '依赖它的调用需要重新配置密钥。'
    if (!await confirmAction('清除已保存的密钥？', '将清除 ' + name + '。' + effect, '清除')) return
    await request('settings/keys/' + encodeURIComponent(name), 'DELETE')
    toast('已清除密钥')
    changed()
  },
}
