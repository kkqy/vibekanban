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
  changed,
  showModal,
  request,
  post,
  toast,
  button,
} from './ui.js'
import { icon } from './icons.js'

// 分区移动现有控件，切换栏目时保留输入内容和各字段的联动。
export function sectionEditor(form, groups, host = form.querySelector('.form-body')) {
  const panels = document.createElement('div')
  panels.className = 'editor-sections'
  const parts = groups.map(([title, glyph, selector], i) => {
    const node = document.createElement('section')
    const roots = [...host.children].filter(el => el.matches(selector))
    const number = String(i + 1).padStart(2, '0')
    const mark = ['c', 'd'].includes(S.style) ? number : icon(glyph, 16)
    node.className = 'editor-part stack'
    node.tabIndex = -1
    node.innerHTML = `<h3><span>${mark}</span>${title}</h3>`
    node.append(...roots)
    panels.append(node)
    return node
  })
  host.prepend(panels)
  host.querySelector('[autofocus]')?.focus()
  if (!['b', 'd', 'e'].includes(S.style)) return

  const menu = document.createElement('div')
  menu.className = 'editor-menu'
  const single = S.style !== 'e'
  function show(current) {
    for (const [i, part] of parts.entries()) {
      part.hidden = single && part !== current
      menu.children[i].setAttribute('aria-current', current === part ? 'location' : 'false')
    }
  }
  for (const part of parts) {
    const entry = document.createElement('button')
    entry.type = 'button'
    entry.innerHTML = part.querySelector('h3').innerHTML
    entry.onclick = () => {
      show(part)
      part.focus({ preventScroll: true })
      part.scrollIntoView({ block: 'nearest' })
    }
    menu.append(entry)
  }
  panels.prepend(menu)
  show(parts[0])
  // 浏览器校验隐藏分区中的必填项时，先定位第一处错误再交给原生提示。
  form.addEventListener('invalid', () => show(panels.querySelector('.editor-part:has(:invalid)')), true)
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
          option(value, value === 'stdio' ? '本地命令（stdio）' : name, server.transport)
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
      changed()
      toast(title + '已保存')
    },
    'editor management-editor'
  )
  sectionEditor(form, [
    ['基本信息', mcp ? 'plug' : 'skill', '.field:has([name=name], [name=description])'],
    [mcp ? '连接配置' : '技能指令', mcp ? 'network' : 'file', '.field:has([name=transport], [name=content]), fieldset, small'],
    ['默认启用', 'terminal', '.field:has(.enabled-clients)'],
  ])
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
  const { markdown } = await import('./detail.js')
  const item = await request('extensions/' + encodeURIComponent(id))
  showModal(
    esc(item.name),
    `<div class="modal-body stack"><p>${esc(item.description)}</p>${markdown(item.content)}
    ${item.dir ? `<small>资源目录　${esc(item.dir)}</small>` : ''}</div>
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
