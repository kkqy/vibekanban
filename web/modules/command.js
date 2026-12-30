import { icon } from '../icons.js'
import { state as S, moduleEnabled, esc, byID, uid, select, option, input, area, button } from '../ui.js'

export function projectCommands(host, commands) {
  if (!moduleEnabled('command')) {
    host.innerHTML = '<b>项目命令</b><small>命令模块已停用。启用后可添加或修改命令。</small>' +
      commands.map(cmd => `<details class="addon"><summary>${esc(cmd.name)}</summary>
        <dl><dt>可执行程序</dt><dd>${esc(cmd.program)}</dd>
        <dt>工作目录</dt><dd>${esc(cmd.directory || '项目根目录')}</dd>
        <dt>参数</dt><dd><pre class="path">${esc((cmd.args || []).join('\n'))}</pre></dd>
        <dt>超时</dt><dd>${cmd.timeout ? cmd.timeout + ' 秒' : '跟随全局时限'}</dd></dl></details>`).join('')
    return
  }
  const presets = {
    Go: ['test\n./...', 'build\n./...', 'fmt\n./...', 'vet\n./...'],
    npm: ['test', 'run\nbuild', 'run\nformat', 'run\nlint'],
  }
  const purposes = ['测试', '构建', '格式化', '静态检查']
  host.innerHTML =
    '<div class="row spread"><b>项目命令</b>' +
    button('add-command', '添加命令', 'plus', 'text-btn') +
    '</div>' +
    '<small>蓝图可按名称选用。程序在后端运行，参数每行一项，原样传入。</small><div class="command-list stack"></div>'
  const list = host.querySelector('.command-list')
  function append(cmd) {
    const row = document.createElement('details')
    row.className = 'addon'
    row.open = !cmd
    row.dataset.id = cmd?.id || uid()
    row.innerHTML = `<summary>${icon('terminal', 16)}<span>${esc(cmd?.name || '新命令')}</span>${icon('down', 14)}</summary>
      <div class="stack command-fields">
        ${select('tool', '工具', ['自定义', ...Object.keys(presets)].map(name => option(name, name)).join(''))}
        ${select('purpose', '预设用途', purposes.map((name, i) => option(i, name)).join(''))}
        ${input('cmdName', '命令名称', cmd?.name, 'required placeholder="如，单元测试"')}
        <div class="two-col">${input('program', '可执行程序', cmd?.program, 'required placeholder="如，go" spellcheck="false"')}${input('directory', '工作目录', cmd?.directory, 'placeholder="项目根目录" spellcheck="false"')}</div>
        ${area('args', '参数', (cmd?.args || []).join('\n'), 'rows="3" placeholder="每行填写一个参数" spellcheck="false"')}
        <div class="two-col">${input('timeout', '超时秒数', cmd?.timeout || '', 'type="number" min="0" step="1" placeholder="跟随全局时限"')}
        <div class="row">${button('remove-command', '移除命令', 'trash', 'text-btn danger-text')}</div></div>
      </div>`
    const get = (name) => row.querySelector('[name=' + name + ']')
    const title = get('cmdName')
    title.oninput = () => {
      row.querySelector('summary span').textContent = title.value.trim() || '新命令'
    }
    const tool = get('tool')
    const purpose = get('purpose')
    purpose.closest('.field').hidden = true
    tool.onchange = purpose.onchange = () => {
      const args = presets[tool.value]
      purpose.closest('.field').hidden = !args
      if (!args) return
      title.value = tool.value + ' ' + purposes[purpose.value]
      title.oninput()
      get('program').value = tool.value === 'Go' ? 'go' : 'npm'
      get('args').value = args[purpose.value]
    }
    row.querySelector('[data-do=remove-command]').onclick = () => row.remove()
    row.read = () => ({
      id: row.dataset.id,
      name: title.value.trim(),
      program: get('program').value.trim(),
      args: get('args').value ? get('args').value.split('\n') : [],
      directory: get('directory').value.trim(),
      timeout: Number(get('timeout').value),
    })
    list.append(row)
    if (!cmd) title.focus()
  }
  commands.forEach(append)
  host.querySelector('[data-do=add-command]').onclick = () => append()
  return () => [...list.children].map((row) => row.read())
}

export function commandEditor(el, c) {
  const commands = S.project.commands || []
  el.innerHTML =
    select(
      'commandId',
      '项目命令',
      option('', '请选择命令') + commands.map(cmd => option(cmd.id, cmd.name, c.commandId)).join(''),
      'required',
      '在项目设置中维护命令。返回非零退出码时走「未通过」，程序无法启动或超时走「执行失败」。'
    ) +
    '<pre class="path"></pre>' +
    (commands.length || !moduleEnabled('command') ? '' : button('project-edit', '前往项目设置添加命令', 'settings', 'btn'))
  const chosen = el.querySelector('select')
  chosen.onchange = () => {
    const cmd = byID(commands, chosen.value)
    const view = el.querySelector('pre')
    view.hidden = !cmd
    if (cmd)
      view.textContent =
        [cmd.program, ...(cmd.args || [])].join(' ') + '\n工作目录 ' + (cmd.directory || '项目根目录')
  }
  chosen.onchange()
  el.read = () => ({ commandId: chosen.value })
}
