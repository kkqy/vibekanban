import {
  state as S,
  $,
  esc,
  input,
  area,
  select,
  option,
  check,
  modalForm,
  showModal,
  request,
  post,
  toast,
  button,
  agentMark,
  byID,
} from './ui.js'
import { markdown } from './detail.js'

export const protocols = {
  responses: 'OpenAI Responses',
  openai: 'OpenAI Chat Completions',
  anthropic: 'Anthropic Messages',
  gemini: 'Gemini API',
}
const addresses = {
  responses: 'https://api.openai.com/v1',
  openai: 'https://api.openai.com/v1',
  anthropic: 'https://api.anthropic.com',
  gemini: 'https://generativelanguage.googleapis.com',
}

function suggestedURL(client, protocol) {
  const prefix = client === 'opencode' ? { anthropic: '/v1', gemini: '/v1beta' }[protocol] : ''
  return addresses[protocol] + (prefix || '')
}

export function supplierEditor(item, preferred) {
  const first = preferred || S.providers.find((p) => p.available)?.id || 'codex'
  const endpoints = S.providers
    .map((client) => {
      const { id, name } = client
      const endpoint = item?.clients[id]
      const active = item ? !!endpoint : first === id
      const protocol = endpoint?.protocol || client.protocols[0]
      const choice =
        client.protocols.length > 1
          ? select(
              id + '-protocol',
              name + ' 协议',
              client.protocols.map((key) => option(key, protocols[key], protocol)).join('')
            )
          : ''
      const auth =
        id === 'claude'
          ? select(
              'claude-auth',
              'Claude Code 认证方式',
              option('api-key', 'API Key · x-api-key', endpoint?.auth) +
                option('bearer', 'Bearer · Authorization', endpoint?.auth)
            )
          : ''
      return `<section class="endpoint">
      <div class="row">${agentMark(id)}${check('clients', name, active, `value="${id}"`)}
      <small>${client.protocols.length === 1 ? protocols[protocol] : '可选协议'}</small></div>
      <fieldset aria-label="${esc(name)} 接口" class="stack" ${active ? '' : 'hidden disabled'}>
        ${choice}${auth}
        <div class="endpoint-base">
          ${input(id + '-baseUrl', name + ' 接口地址', endpoint?.baseUrl, `required type="url" spellcheck="false" placeholder="${suggestedURL(id, protocol)}"`)}
          <button type="button" data-address="${id}" class="text-btn" aria-label="填入 ${esc(name)} 官方地址">填入官方地址</button></div>
        ${input(
          id + '-models',
          name + ' 模型列表',
          endpoint?.models.join(', '),
          (id === 'opencode' ? 'required ' : '') +
            'placeholder="用逗号分隔，首个为默认模型" spellcheck="false"'
        )}
      </fieldset></section>`
    })
    .join('')
  const form = modalForm(
    item?.id ? '编辑供应商' : '添加供应商',
    input('name', '供应商名称', item?.name, 'required autofocus placeholder="如，团队网关"') +
      input(
        'keyEnv',
        '密钥名称',
        item?.keyEnv,
        'placeholder="TEAM_API_KEY" autocomplete="off" spellcheck="false"',
        '填写系统设置中的密钥名称或服务端环境变量名。无需密钥时留空。'
      ) +
      '<div class="field"><b>适用客户端</b><small>勾选后分别填写接口。模型列表可留空，OpenCode 至少需要一个模型。</small></div>' +
      '<div class="endpoints">' +
      endpoints +
      '</div>',
    '保存供应商',
    async (data) => {
      const clients = {}
      for (const id of data.getAll('clients')) {
        const protocol = data.get(id + '-protocol') || byID(S.providers, id).protocols[0]
        clients[id] = {
          protocol,
          baseUrl: data.get(id + '-baseUrl'),
          models: data.get(id + '-models').split(/[,，\n]/),
        }
        if (id === 'claude') clients[id].auth = data.get('claude-auth')
      }
      const body = { name: data.get('name'), keyEnv: data.get('keyEnv'), clients }
      const saved = item?.id
        ? await request('suppliers/' + item.id, 'PUT', body)
        : await post('suppliers', body)
      toast(saved.missingKey ? '供应商已保存，运行环境尚未配置 ' + saved.keyEnv : '供应商已保存')
    },
    'editor'
  )
  for (const el of form.querySelectorAll('[name=clients]'))
    el.onchange = () => {
      const fields = el.closest('.endpoint').querySelector('fieldset')
      fields.disabled = fields.hidden = !el.checked
    }
  for (const btn of form.querySelectorAll('[data-address]'))
    btn.onclick = () => {
      const field = form.elements[btn.dataset.address + '-baseUrl']
      field.value = field.placeholder
      field.focus()
    }
  const protocol = form.elements['opencode-protocol']
  if (protocol)
    protocol.onchange = () =>
      (form.elements['opencode-baseUrl'].placeholder = suggestedURL('opencode', protocol.value))
}

export const transports = { http: 'Streamable HTTP', sse: 'SSE', stdio: '标准输入输出' }
const pairs = (values) =>
  Object.entries(values || {})
    .map(([k, v]) => k + '=' + v)
    .join('\n')
function values(text) {
  return Object.fromEntries(
    text
      .split('\n')
      .filter((line) => line.trim())
      .map((line) => {
        const at = line.indexOf('=')
        const key = line.slice(0, at).trim()
        if (at < 1 || !key) throw new Error('请按每行 名称=值 的格式填写')
        return [key, line.slice(at + 1)]
      })
  )
}

function serverInputs(server = {}) {
  const multiline = 'rows="3" spellcheck="false"'
  return (
    select(
      'transport',
      '连接方式',
      Object.entries(transports)
        .map(([value, name]) =>
          option(value, value === 'stdio' ? '本地命令 · stdio' : name, server.transport)
        )
        .join('')
    ) +
    '<fieldset class="stack remote-server">' +
    input(
      'url',
      '服务地址',
      server.url,
      'required placeholder="https://example.com/mcp" spellcheck="false"'
    ) +
    area(
      'headers',
      '请求头',
      pairs(server.headers),
      multiline + ' placeholder="Authorization=Bearer ${TOKEN}"'
    ) +
    '</fieldset><fieldset class="stack local-server">' +
    input('command', '启动命令', server.command, 'required placeholder="如，npx" spellcheck="false"') +
    area('args', '启动参数', (server.args || []).join('\n'), multiline + ' placeholder="每行一个参数"') +
    input('dir', '工作目录', server.dir, 'placeholder="可选，填写服务端目录" spellcheck="false"') +
    area('env', '环境变量', pairs(server.env), multiline + ' placeholder="API_KEY=${TEAM_API_KEY}"') +
    '</fieldset><small>请求头和环境变量每行一组 名称=值，支持用 ${名称} 引用系统设置中的密钥或环境变量。保留 •••••• 即可沿用原值。</small>'
  )
}

export function extensionEditor(kind, item) {
  const mcp = kind === 'mcp'
  const title = mcp ? 'MCP 服务' : '技能'
  const form = modalForm(
    (item ? '编辑' : '新建') + (mcp ? ' ' : '') + title,
    input('name', title + '名称', item?.name, 'required autofocus') +
      input('description', '简短说明', item?.description, 'placeholder="用途或适用场景"') +
      (mcp
        ? serverInputs(item?.server)
        : area(
            'content',
            '技能指令',
            item?.content,
            'required rows="9" placeholder="填写技能正文，支持 Markdown" spellcheck="false"',
            item?.dir
              ? '调用时可使用原目录中的资源。编辑只更新看板副本。'
              : '名称和说明已单独填写，这里只写 SKILL.md 的正文。'
          )) +
      `<div class="field"><b>为客户端默认启用</b>
      <div class="enabled-clients">${S.providers.map((a) => check('clients', a.name, item?.clients?.includes(a.id), `value="${a.id}"`)).join('')}</div>
      <small class="enabled-help"></small></div>`,
    mcp ? '保存 MCP 服务' : '保存技能',
    async (data) => {
      const body = {
        kind,
        name: data.get('name'),
        description: data.get('description'),
        clients: data.getAll('clients'),
      }
      if (mcp) {
        const transport = data.get('transport')
        body.server =
          transport === 'stdio'
            ? {
                transport,
                command: data.get('command'),
                dir: data.get('dir'),
                args: data.get('args') ? data.get('args').split('\n') : [],
                env: values(data.get('env')),
              }
            : { transport, url: data.get('url'), headers: values(data.get('headers')) }
      } else body.content = data.get('content')
      if (item) await request('extensions/' + encodeURIComponent(item.id), 'PUT', body)
      else await post('extensions', body)
      toast(title + '已保存')
    },
    'editor management-editor'
  )
  const help = form.querySelector('.enabled-help')
  help.textContent = '不勾选时，仍可在代理配置中单独选择。'
  if (!mcp) return
  const transport = form.elements.transport
  transport.onchange = () => {
    const local = form.querySelector('.local-server')
    const remote = form.querySelector('.remote-server')
    const codex = form.querySelector('[value=codex]')
    local.disabled = local.hidden = transport.value !== 'stdio'
    remote.disabled = remote.hidden = !local.hidden
    codex.disabled = transport.value === 'sse'
    help.textContent = codex.disabled
      ? 'Codex 不支持 SSE，保存后将为它停用该服务。'
      : '不勾选时，仍可在代理配置中单独选择。'
  }
  transport.onchange()
}

export async function skillPreview(id) {
  const item = await request('extensions/' + encodeURIComponent(id))
  showModal(
    esc(item.name),
    `<div class="modal-body stack"><p>${esc(item.description)}</p>${markdown(item.content)}
    ${item.dir ? `<small>资源目录 · ${esc(item.dir)}</small>` : ''}</div>
    <footer>${button('export-skill', '下载 SKILL.md', 'download')}${button('extension-edit', '编辑', 'edit', 'btn primary', `data-ext="${esc(id)}"`)}</footer>`,
    'editor'
  )
  $('#modal [data-do="export-skill"]').onclick = () => {
    const content = `---\nname: ${JSON.stringify(item.name)}\ndescription: ${JSON.stringify(item.description)}\n---\n\n${item.content}\n`
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([content], { type: 'text/markdown' }))
    link.download = 'SKILL.md'
    link.click()
    URL.revokeObjectURL(link.href)
  }
}
