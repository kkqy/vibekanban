import {
  state, $, $$, esc, showModal, modalForm, button, uid, api, toast, request, post,
  byID, input, select, changed, navigateOrRefresh,
} from '../ui.js'
import { icon } from '../icons.js'
import { sectionEditor } from '../manage-forms.js'
import { agentFields, agentSelection, launchOptions, modelSuggestions } from '../fields.js'
import { modelFields, readModelFields } from '../model-options.js'

export function setupAgent(id) {
  const a = byID(state.providers, id)
  const supplier = byID(state.suppliers, a.defaultSupplierId)
  const key = supplier ? supplier.keyEnv : a.keyName
  const login = {codex:' login', claude:' auth login', gemini:'', opencode:' auth login'}[id]
  const managed = a.managed && a.executable === a.managed.executable
  const windows = a.executable?.includes('\\')
  const quote = (path) => "'" + path.replaceAll("'", windows ? "''" : "'\\''") + "'"
  let command = quote(a.executable || id)
  if (windows) {
    if (managed && a.executable.endsWith('.js')) command = quote(a.managed.node || 'node') + ' ' + command
    command = '& ' + command
  } else if (managed && a.managed.node) {
    command = 'PATH=' + quote(a.managed.node.slice(0, -5)) + ':"$PATH" ' + command
  }
  showModal(
    esc(a.name),
    `<div class="modal-body guide">
    <h3>使用密钥</h3>
    <p>${supplier ? '默认供应商为「' + esc(supplier.name) + '」。' : ''}${key ? '可在系统设置中保存密钥，也可以使用服务端环境变量。' : '当前供应商未指定密钥名称，可在供应商设置中修改。'}</p>
    ${key ? `<div>${button('key-edit', '设置 ' + esc(key), '', 'btn compact', `data-name="${esc(key)}"`)}</div>` : ''}
    <h3>使用客户端账号</h3>
    ${a.executable ? `<p>在看板运行环境中以同一用户执行以下命令${windows ? '（PowerShell）' : ''}。Docker 部署请在容器内执行。</p>
    <pre>${esc(command + login)}</pre>` : '<p>请先安装客户端，或在启动方案中指定程序路径。</p>'}
    <p>检测到程序不代表已登录。会话与上下文压缩由客户端管理。</p>
  </div><footer>${button('close', '知道了', '', 'btn primary')}</footer>`
  )
}

export function profileEditor(profile) {
  const form = modalForm(
    profile?.id ? '编辑代理配置' : '新建代理配置',
    input('name', '配置名称', profile?.name, 'required autofocus placeholder="日常审查"') +
      '<div class="profile-control"></div><p class="hint extension-note">以上选择只影响看板附加的扩展。客户端还可能加载自己的配置。</p>',
    '保存配置',
    async (data) => {
      const body = { name: data.get('name'), value: fields.read() }
      if (profile?.id) await request('profiles/' + profile.id, 'PUT', body)
      else await post('profiles', body)
      changed()
      toast('代理配置已保存')
    },
    'editor management-editor profile-editor'
  )
  const fields = agentFields(profile?.value, true)
  form.querySelector('.profile-control').append(fields)
  fields.prepend(form.elements.name.closest('.field'))
  fields.append(form.querySelector('.extension-note'))
  sectionEditor(form, [
    ['名称与客户端', 'robot', '.field:has([name=name], [name=provider]), .ability, p:not(.extension-note)'],
    ['接入与启动', 'network', '.profile-links, .profile-note'],
    ['模型与指令', 'cube', '.model-editor, .field:has([name=instructions])'],
    ['附加扩展', 'plug', '.field:has(.choices), .extension-note'],
  ], fields)
}

export async function saveLaunches(provider, launches) {
  const saved = await request('providers/' + provider.id + '/launches', 'PUT', launches)
  changed()
  const active = byID(saved.items, saved.activeId)
  toast(provider.name + ' 已应用' + (active ? '「' + active.name + '」' : '客户端默认方案'))
}

export function launchEditor(provider) {
  const launches = structuredClone(provider.launches)
  const [configLabel, configHelp] = {
    codex: ['原生配置名称', '填写 Codex 的 --profile 配置名，例如 work。'],
    claude: ['设置文件路径', '填写 Claude Code 设置文件的绝对路径，例如 /config/claude/settings.json。'],
    gemini: ['用户目录', '填写包含 .gemini 的目录绝对路径。可同时使用供应商和 MCP 服务。'],
    opencode: ['配置文件路径', '填写 OpenCode 配置文件的绝对路径，例如 /config/opencode.json。'],
  }[provider.id]
  const form = modalForm(
    provider.name + ' 启动方案',
    '<p class="hint">保存后将更新该客户端的默认方案。固定其他方案的代理和正在执行的调用不受影响。</p>' +
      '<div class="launch-toolbar row">' +
      select('activeId', '启用方案', '') +
      button('launch-new', '新增方案', 'plus', 'btn compact') +
      '</div><div class="launch-fields stack"></div>',
    '保存并应用',
    () => saveLaunches(provider, launches), 'editor launch-editor'
  )
  const picker = form.elements.activeId
  const holder = form.querySelector('.launch-fields')
  const suggest = modelSuggestions()
  function show(id) {
    launches.activeId = id
    picker.innerHTML = launchOptions(launches)
    const item = byID(launches.items, id)
    if (!item) {
      holder.innerHTML =
        '<p class="hint">自动查找 ' + esc(provider.id) + ' 程序。已保存的其他启动方案和所选供应商会保留。</p>'
      return
    }
    holder.innerHTML =
      input('name', '方案名称', item.name, 'required') +
      input(
        'executable',
        '程序路径',
        item.executable,
        'placeholder="留空自动查找 ' + provider.id + '"',
        '使用看板运行环境中的绝对路径。Docker 部署时请填写容器内路径。'
      ) +
      input('config', configLabel, item.config, 'placeholder="留空跟随客户端"', configHelp) +
      '<small>调用和代理未指定的模型设置使用本方案。留空跟随所用供应商或客户端。</small>' +
      `<div class="model-editor stack">${modelFields(provider.id, item, '默认模型')}</div>` +
      '<div class="row spread">' +
      button('launch-copy', '复制方案', 'copy', 'text-btn') +
      button('launch-remove', '删除方案', 'trash', 'btn compact red') +
      '</div>'
    suggest(holder.querySelector('.model-editor'), agentSelection({ provider: provider.id, launchId: 'native' }))
    holder.querySelector('[data-do=launch-copy]').onclick = () => add(item)
    holder.querySelector('[data-do=launch-remove]').onclick = () => {
      launches.items = launches.items.filter((v) => v.id !== id)
      show('')
    }
  }
  function add(source) {
    const base = source ? source.name + ' 副本' : '方案'
    let n = 1
    while (launches.items.some((item) => item.name === base + ' ' + n)) n++
    const item = { ...structuredClone(source), name: base + ' ' + n, id: uid() }
    launches.items.push(item)
    show(item.id)
    form.elements.name.select()
  }
  holder.oninput = ({ target }) => {
    const item = byID(launches.items, launches.activeId)
    if (target.closest('.model-editor')) {
      const { model, modelOptions } = readModelFields(holder)
      item.model = model
      item.modelOptions = modelOptions
      return
    }
    item[target.name] = target.value
    if (target.name === 'name') picker.selectedOptions[0].textContent = target.value || '未命名方案'
  }
  picker.onchange = () => show(picker.value)
  form.querySelector('[data-do=launch-new]').onclick = () => add()
  if (launches.items.length) show(launches.activeId)
  else add()
}

export function importForm(mode = 'scan') {
  const modes = [
    ['scan', '扫描本机'],
    ['files', '选择文件'],
    ['text', '粘贴配置'],
  ]
  showModal(
    '导入扩展',
    `<form id="import-form">
    <div class="modal-body form-body">
      <div class="tabs">${modes.map(([id, label]) => `<button type="button" data-do="source" data-source="${id}" aria-pressed="${mode === id}">${label}</button>`).join('')}</div>
      ${
        mode === 'scan'
          ? `<div class="guide"><p>查找看板所在机器上 Codex、Claude Code、Gemini CLI、OpenCode 和 Cursor 的 MCP 配置与技能。</p>
        <pre>${esc(state.data.importDir)}</pre><p>扫描只读取配置，预览后可选择要导入的项目。</p></div>`
          : mode === 'files'
            ? `<label>配置或技能文件<input id="files" type="file" required multiple accept=".json,.jsonc,.toml,.md"></label>
        <p class="hint">可同时选择多个 JSON、JSONC、TOML 或 SKILL.md 文件。含脚本的技能建议使用本机扫描。</p>`
            : `<label>配置内容<textarea id="paste" required rows="8" spellcheck="false" placeholder='{"mcpServers":{"docs":{"type":"http","url":"https://example.com/mcp"}}}'></textarea></label>
        <p class="hint">可粘贴 MCP 配置或以 --- 开头的 SKILL.md 全文。</p>`
      }
      <div id="preview"></div><p class="form-error" role="alert"></p>
    </div>
    <footer>${button('close', '取消')}<button class="btn primary" id="import-next">${mode === 'scan' ? '扫描并预览' : '预览配置'}</button></footer>
  </form>`
  )
  const form = $('#import-form')
  const preview = $('#preview')
  const next = $('#import-next')
  const error = form.querySelector('.form-error')
  let request
  let items
  const selected = () => $$('#preview input:checked').map((el) => items[el.value])
  form.oninput = (e) => {
    if (e.target.closest('#preview')) {
      const index = e.target.value
      if (e.target.checked) {
        for (const input of $$('#preview input:checked')) {
          if (input !== e.target && items[index].target === items[input.value].target) input.checked = false
        }
      }
      next.textContent = '导入所选 (' + selected().length + ')'
      next.disabled = !selected().length
    } else {
      items = null
      preview.innerHTML = error.textContent = ''
      next.textContent = '预览配置'
      next.disabled = false
    }
  }
  form.onsubmit = async (e) => {
    e.preventDefault()
    error.textContent = ''
    next.disabled = true
    try {
      if (items?.length) {
        request.selected = selected().map((item) => item.source + '\n' + item.id)
        const response = await api('import', 'POST', request)
        $('#modal').close()
        const kinds = new Set(selected().map((item) => item.kind))
        if (state.page === 'extensions' && kinds.size === 1)
          navigateOrRefresh(kinds.has('skill') ? 'extensions/skills' : 'extensions')
        else changed()
        toast(`已导入 ${response.imported} 个扩展`)
        return
      }
      request = { scan: mode === 'scan', files: [] }
      if (mode === 'files') {
        for (const file of $('#files').files)
          request.files.push({ name: file.name, content: await file.text() })
      } else if (mode === 'text') {
        request.files.push({ name: '粘贴配置', content: $('#paste').value })
      }
      const res = await api('import', 'POST', request)
      items = res.items || []
      const issues = (res.problems || []).map((p) => `<p class="warning">${esc(p)}</p>`).join('')
      if (!items.length) {
        preview.innerHTML = issues || '<p class="notice">没有发现可导入的扩展，请换一个来源试试。</p>'
        return
      }
      const used = new Set()
      preview.innerHTML = `<h3>选择要导入的扩展</h3><div class="preview-list">${items
        .map((item, i) => {
          const replace =
            state.data.extensions.find((ext) => ext.name === item.name && ext.kind === item.kind) ||
            byID(state.data.extensions, item.id)
          item.target = replace?.id || item.id
          const duplicate = used.has(item.target)
          used.add(item.target)
          return `<label class="preview-item"><input type="checkbox" value="${i}" ${!duplicate && !replace ? 'checked' : ''}>
          ${icon(item.kind === 'skill' ? 'skill' : 'plug', 18)}
          <span><strong>${esc(item.name)}</strong> <small>${replace ? '覆盖已有配置' : item.kind === 'mcp' ? 'MCP' : '技能'}</small>
          <span class="source">${esc(item.source)}</span></span></label>`
        })
        .join(
          ''
        )}</div>${issues}<p class="hint">同名扩展只能选择一个来源。MCP 可能启动本机命令，请只导入可信配置。</p>`
      next.textContent = '导入所选 (' + selected().length + ')'
      preview.scrollIntoView({ block: 'nearest' })
    } catch (err) {
      error.textContent = err.message
    } finally {
      next.disabled = !!items?.length && !selected().length
    }
  }
}
