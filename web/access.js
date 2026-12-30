import {
  $, state as S, esc, byID, button, actionLink, badge, input, area, option, select, check,
  modalForm, confirmAction, showModal, request, post, changed, toast, jsonPanel, date,
} from './ui.js'
import { typeName } from './fields.js'

export function renderApps(host, apps) {
  host.innerHTML = `<div class="row spread wrap">
    <p class="hint">每个应用使用独立密钥。在项目的「操作」目录中打开「开放设置」授权。</p>
    ${button('app-edit', '新建应用', 'plus', 'btn primary')}</div>
    ${apps.map(app => {
      const attrs = `data-id="${esc(app.id)}" data-name="${esc(app.name)}" data-enabled="${app.enabled}"`
      return `<section class="panel stack">
        <div class="row spread wrap"><div class="row wrap"><h2>${esc(app.name)}</h2>
          ${app.enabled ? badge('done', '已启用') : badge('stopped', '已停用')}
          <small>创建于 ${date(app.createdAt)}</small></div>
          <div class="actions wrap">
            ${button('app-edit', '改名', 'edit', 'btn compact', attrs)}
            ${button('app-toggle', app.enabled ? '停用' : '启用', app.enabled ? 'pause' : 'play', 'btn compact', attrs)}
            ${button('app-rotate', '重置密钥', 'refresh', 'btn compact', attrs)}
          </div></div>
        ${app.operations?.length ? '<div class="row wrap"><b>已授权操作</b>' + app.operations.map(op =>
          button('open-project', esc(op.projectName + ' / ' + op.name + ' · ' + op.key), 'external', 'text-btn',
            `data-id="${esc(op.projectId)}" data-page="operations"`)).join('') + '</div>' : '<small>尚未授权操作</small>'}
      </section>`
    }).join('')}`
}

function showToken({ name, token }) {
  showModal(esc(name) + ' 的应用密钥', `<div class="modal-body stack">
    <p>密钥仅显示一次。请保存在调用方后端，遗失后需重置。</p>
    ${input('token', '应用密钥', token, 'readonly autocomplete="off" spellcheck="false"')}</div>
    <footer>${button('close', '关闭')}${button('copy-token', '复制密钥', 'copy', 'btn primary')}</footer>`)
  const field = $('#modal [name=token]')
  field.select()
  $('#modal').addEventListener('close', () => field.remove(), { once: true })
  changed()
}

async function accessForm(op) {
  const path = 'operations/' + op.id + '/access'
  const [access, apps] = await Promise.all([request(path), request('apps')])
  const { entries, appIds } = access
  const current = entries.length === 1 ? 0 :
    entries.findIndex(e => e.blueprintId === access.blueprintId && e.entryId === access.entryId)
  const form = modalForm('开放设置 · ' + op.name,
    check('enabled', '允许外部应用调用', access.enabled) +
    input('key', '接口标识', access.key, 'placeholder="如 build-release" maxlength="80" spellcheck="false"',
      '所有项目中唯一。以英文字母或数字开头，可包含下划线和连字符。改动后调用地址会改变。') +
    select('entry', '返回结果的蓝图入口',
      option('', entries.length ? '请选择入口' : '暂无有效入口', current < 0 ? '' : null) +
      entries.map((e, i) => {
        const repeated = entries.some(other => e !== other && e.blueprintId === other.blueprintId && e.entryName === other.entryName)
        return option(String(i), e.blueprintName + ' v' + e.version + ' / ' + e.entryName + (repeated ? ' · ' + e.entryId : ''), String(current))
      }).join(''),
      '', entries.length ? '只有所选入口负责回复，需连接「返回操作结果」或「返回操作错误」。其他监听入口仍会执行。' : '请先在蓝图中添加此操作的事件入口，保存并启用蓝图。') +
    (!entries.length ? actionLink('blueprints', '查看蓝图', 'network', 'text-btn') : '') +
    `<div class="field"><div class="row spread wrap"><b>授权应用</b>${actionLink('settings/apps', '管理外部应用', 'settings', 'text-btn')}</div>
      <div class="field-checks">${apps.map(app => check('appIds', app.name + (app.enabled ? '' : '（已停用）'),
        appIds.includes(app.id), `value="${esc(app.id)}"`)).join('')}</div>
      <small>不选择应用时，仅可在接口文档中试调。</small></div>
      ${access.problem ? '<p class="notice">' + esc(access.problem) + '</p>' : ''}`,
    '保存设置', async data => {
      const entry = entries[data.get('entry')]
      const saved = await request(path, 'PUT', {
        enabled: data.has('enabled'), key: data.get('key').trim(), appIds: data.getAll('appIds'),
        blueprintId: entry?.blueprintId || '', entryId: entry?.entryId || '',
      })
      changed(S.project.id)
      toast(saved.enabled ? '已开放，可在接口文档中试调' : '已保存开放设置')
    })
  const { enabled, key, entry } = form.elements
  enabled.onchange = () => {
    key.required = entry.required = enabled.checked
  }
  enabled.onchange()
}

function schemaFields(schema, output = false) {
  const fields = output ? schema.outputs : schema.params
  const title = output ? '输出参数' : '输入参数'
  if (!fields?.length) return `<p class="muted">无${title}</p>`
  return `<section class="api-fields"><h3>${title}</h3>
    ${fields.map(f => `<div><code>${esc(f.key)}</code><span>${esc(f.name)} · ${esc(typeName(f.type, schema))}
      ${output ? '' : f.required ? ' · 必填' : ' · 可选'}${f.default !== undefined ? ' · 默认值 ' + esc(JSON.stringify(f.default)) : ''}
      ${f.description ? '<small>' + esc(f.description) + '</small>' : ''}</span></div>`).join('')}
  </section>`
}

async function operationDocs(id) {
  const path = 'operations/' + id
  const { schema, example, available, problem } = await request(path + '/access')
  const root = location.origin + '/api/open/v1'
  const url = root + '/operations/' + schema.key
  const auth = '-H "Authorization: Bearer $APP_TOKEN"'
  const payload = JSON.stringify(example, null, 2)
  const command = `curl ${auth} -H 'Content-Type: application/json' \\
  --data-binary @- "${url}/calls" <<'JSON'
${payload}
JSON`
  const content = `<div class="api-guide stack">
    <p>由独立站后端发起请求。密钥只保存在后端环境变量 <code>APP_TOKEN</code> 中，勿下发到浏览器。</p>
    <pre class="path">GET ${esc(root)}/operations
GET ${esc(url)}
POST ${esc(url)}/calls</pre>
    ${schemaFields(schema)}
    ${schemaFields(schema, true)}
    ${schema.types?.length ? jsonPanel('结构体和枚举', schema.types) : ''}
    <h3>发起调用</h3>
    <p><code>args</code> 使用本操作的接口字段名。可用 <code>externalId</code> 关联业务记录，重试时复用同一 <code>Idempotency-Key</code> 请求头。</p>
    <pre class="path">${esc(command)}</pre>
    <h3>查询结果和下载文件</h3>
    <p>将返回的 <code>callId</code> 填入 <code>CALL_ID</code>，查询 <code>status</code> 和 <code>progress</code>。成功后从 <code>result</code> 读取结果。</p>
    <pre class="path">curl ${auth} "${esc(root)}/calls/$CALL_ID"</pre>
    <p>如有文件，将 <code>files[].downloadUrl</code> 中的相对路径填入 <code>DOWNLOAD_URL</code>，由后端使用同一应用密钥下载。</p>
    <pre class="path">curl ${auth} "${esc(location.origin)}$DOWNLOAD_URL" -o result</pre>
    <p>当状态为 <code>succeeded</code>（成功）、<code>failed</code>（失败）或 <code>cancelled</code>（已取消）时停止查询。失败原因见 <code>error</code>。</p>
    </div>`
  const title = '接口文档 · ' + schema.name + ' v' + schema.version
  if (!available) {
    showModal(esc(title), `<div class="modal-body stack"><p class="notice">${esc(problem || '暂时无法试调，请检查开放设置。')}</p>
      ${content}</div><footer>${button('close', '关闭')}${button('op-access', '开放设置', 'globe', 'btn primary', `data-id="${esc(id)}"`)}</footer>`, 'editor api-docs')
    return
  }
  const form = modalForm(title,
    '<div class="tabs"><button type="button" aria-pressed="true">接口说明</button><button type="button" aria-pressed="false">在线试调</button></div>' +
    content + area('payload', '请求内容（JSON）', payload, 'required rows="10" spellcheck="false"', '试调按蓝图生效版本真实执行，无需密钥。修改示例时请保留接口字段名。'),
    '发起试调', async data => {
      let body
      try {
        body = JSON.parse(data.get('payload'))
      } catch {
        throw new Error('请检查试调内容的 JSON 格式')
      }
      const call = await post(path + '/test-call', body)
      location.hash = 'calls/' + call.callId
    }, 'editor api-docs', '关闭')
  form.querySelector('footer').insertAdjacentHTML('afterbegin', actionLink('calls?operationId=' + id, '调用记录', 'history', 'text-btn'))
  const [docs, test] = form.querySelectorAll('.tabs button')
  function selectTab(trial) {
    docs.setAttribute('aria-pressed', !trial)
    test.setAttribute('aria-pressed', trial)
    form.querySelector('.api-guide').hidden = trial
    form.querySelector('.field').hidden = form.querySelector('[type=submit]').hidden = !trial
    form.querySelector('.form-error').textContent = ''
  }
  docs.onclick = () => selectTab(false)
  test.onclick = () => selectTab(true)
  selectTab(false)
}

export const accessActions = {
  'op-access': ({ id }) => accessForm(byID(S.catalog.operations, id)),
  'op-docs': ({ id }) => operationDocs(id),
  'app-edit': ({ id, name, enabled }) => modalForm(id ? '应用改名' : '新建外部应用',
    input('name', '应用名称', name, 'required autofocus placeholder="如，发布服务"'),
    id ? '保存' : '创建并生成密钥', async data => {
      const name = data.get('name')
      if (!id) return showToken(await post('apps', { name }))
      await request('apps/' + id, 'PUT', { name, enabled: enabled === 'true' })
      changed()
      toast('应用名称已更新')
    }),
  'app-toggle': async ({ id, name, enabled }) => {
    const active = enabled !== 'true'
    await request('apps/' + id, 'PUT', { name, enabled: active })
    changed()
    toast(active ? '应用已启用' : '应用已停用')
  },
  'app-rotate': async ({ id, name }) => {
    if (!await confirmAction('重置应用密钥？', '「' + name + '」的旧密钥将立即失效，请同步更新调用方。', '重置密钥')) return
    showToken(await post('apps/' + id + '/rotate', {}))
  },
  'copy-token': async () => {
    const field = $('#modal [name=token]')
    field.select()
    if (!navigator.clipboard) return toast('请手动复制选中的密钥')
    await navigator.clipboard.writeText(field.value)
    toast('已复制密钥')
  },
}
