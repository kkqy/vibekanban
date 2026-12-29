import { state as S, uid, esc, input, select, option, button, iconButton } from '../ui.js'
import { definition, typeChoices, typeName, builtinShapes } from '../fields.js'
import { properties } from './document.js'

// 画布按节点反复读取名称和配置，目录更换时才重建索引。
let library, byKind
export function nodeDefinition(kind) {
  if (library !== S.nodes) {
    library = S.nodes
    byKind = new Map(library.map(node => [node.kind, node]))
  }
  return byKind.get(kind)
}

export const fixedOptions = (kind, key, current) =>
  nodeDefinition(kind).configSchema[key].map((o) => option(o.value, o.label, current)).join('')

export function changeEventDefinition(kind) {
  if (!kind.startsWith('event.task.') && !kind.startsWith('event.document.')) return
  const { name, configSchema } = nodeDefinition(kind)
  const { beforeStatus, status } = configSchema
  const filters = []
  if (beforeStatus && status) {
    filters.push({ key: 'beforeStatus', label: '变更前状态', prefix: '从' })
    filters.push({ key: 'status', label: '变更后状态', prefix: '至' })
  } else if (beforeStatus) filters.push({ key: 'beforeStatus', label: '删除前状态' })
  else if (status) filters.push({ key: 'status', label: '初始状态' })
  return { name, filters }
}

export const list = (items, current) => items.map((x) => option(x.id, x.name, current)).join('')
export const typed = (arr, current) => arr.map((t) => option(t, typeName(t), current)).join('')

export function shapeTypes(definitions = [...S.builtins, ...S.catalog.types]) {
  return [
    ...builtinShapes,
    ...definitions
      .filter((t) => t.kind === 'struct' && !builtinShapes.includes(t.id))
      .map((t) => 'struct:' + t.id),
  ]
}

export const options = (names, current) =>
  Object.entries(names)
    .map(([v, l]) => option(v, l, current))
    .join('')
function operators(ops, type, current) {
  return ops
    .filter(({ value: v }) => {
      if (type === 'text' || v === 'eq' || v === 'ne') return true
      return ['int', 'decimal'].includes(type) && ['lt', 'le', 'gt', 'ge'].includes(v)
    })
    .map((o) => option(o.value, o.label, current))
    .join('')
}

// 只在添加时生成标识，换名字和匹配值都保留原有的引脚。
export function routeEditor(el, kind, c) {
  const buttons = kind === 'ui.buttons'
  const fork = kind === 'fork'
  const keyed = !buttons && !fork
  const keys = [
    'text',
    'int',
    ...[...S.builtins, ...S.catalog.types].filter((d) => d.kind === 'enum').map((d) => 'enum:' + d.id),
  ]
  el.innerHTML =
    (keyed
      ? select('keyType', '匹配值类型', keys.map((t) => option(t, typeName(t), c.keyType)).join(''))
      : '') +
    (kind === 'pick' ? select('type', '输出类型', typeChoices(c.type)) : '') +
    '<div class="route-rows stack"></div>' +
    button('add-route', buttons ? '添加按钮' : '添加分支', 'plus', 'btn compact') +
    '<small class="route-hint"></small>'
  const rows = el.querySelector('.route-rows')
  const add = el.querySelector('[data-do=add-route]')
  const hint = el.querySelector('.route-hint')
  const key = el.querySelector('[name=keyType]')
  function append(item = {}) {
    const row = document.createElement('div')
    row.className = 'route-entry'
    row.dataset.id = item.id || uid()
    const numeric = key?.value === 'int'
    row.innerHTML =
      input('routeName', buttons ? '按钮文字' : '分支名称', item.name, 'required') +
      (keyed
        ? input('matchValue', '匹配值', item.value, numeric ? 'type="number" step="1" required' : '')
        : '') +
      iconButton('remove-route', buttons ? '移除按钮' : '移除分支', 'close')
    row.querySelector('button').onclick = () => row.remove()
    rows.append(row)
  }
  function update() {
    rows.replaceChildren()
    const members = definition(key?.value)?.members
    add.hidden = !!members
    if (members) {
      rows.innerHTML =
        '<div class="row wrap">' +
        members.map((m) => `<span class="choice">${esc(m.name)}</span>`).join('') +
        (kind === 'switch' ? '<span class="choice">未提供</span>' : '') + '</div>'
      hint.textContent = kind === 'switch'
        ? '每个枚举成员对应一个出口。缺少匹配值时走「未提供」。'
        : '每个枚举成员对应一个输入。运行时需要提供匹配值。'
      return
    }
    if (fork) {
      c.outputs.forEach((id, i) => append({ id, name: c.names?.[id] || '分支 ' + (i + 1) }))
      hint.textContent = '已连线的分支会同时开始。'
    } else if (buttons) {
      c.buttons.forEach(append)
      hint.textContent = '每个按钮都有独立出口。取消请求时走「取消」。'
    } else {
      const cases =
        key.value === c.keyType && c.cases?.length
          ? c.cases
          : [0, 1].map((i) => ({ name: '选项 ' + (i + 1), value: i }))
      cases.forEach(append)
      hint.textContent = '匹配值不能重复。没有命中时使用「其他」。'
    }
  }
  add.onclick = () => {
    append()
    rows.lastElementChild.querySelector('input').focus()
  }
  if (key) key.onchange = update
  update()
  el.read = () => {
    const data = keyed ? { keyType: key.value } : {}
    if (kind === 'pick') data.type = el.querySelector('[name=type]').value
    if (key?.value.startsWith('enum:')) return data
    const routes = [...rows.querySelectorAll('.route-entry')].map((row) => {
      const name = row.querySelector('[name=routeName]').value.trim()
      if (!name) throw Error('请填写名称')
      const result = { id: row.dataset.id, name }
      const value = row.querySelector('[name=matchValue]')
      if (value) result.value = key.value === 'int' ? value.valueAsNumber : value.value
      return result
    })
    if (fork) {
      if (routes.length < 2) throw Error('并发至少需要两个分支')
      return {
        outputs: routes.map((r) => r.id),
        names: Object.fromEntries(routes.map((r) => [r.id, r.name])),
      }
    }
    if (!routes.length) throw Error(buttons ? '请添加按钮' : '请添加分支')
    if (buttons) return { buttons: routes }
    if (new Set(routes.map((r) => r.value)).size !== routes.length) throw Error('匹配值不能重复')
    return { ...data, cases: routes }
  }
}

export const sortable = (t) => ['text', 'bool', 'int', 'decimal'].includes(t) || t.startsWith('enum:')

export function arrayPropertyEditor(el, kind, c) {
  const mode = kind.slice(6)
  const ops = nodeDefinition(kind).configSchema.op
  el.innerHTML =
    select('itemType', '元素类型', typeChoices(c.itemType, false)) +
    select('path', mode === 'project' ? '提取属性' : mode === 'sort' ? '排序依据' : '比较依据', '') +
    (ops ? select('op', '比较方式', '') : '') +
    (mode === 'sort'
      ? select('order', '顺序', options({ asc: '升序', desc: '降序' }, c.descending ? 'desc' : 'asc'))
      : '')
  const type = el.querySelector('[name=itemType]')
  const path = el.querySelector('[name=path]')
  const op = el.querySelector('[name=op]')
  type.onchange = () => {
    let fields = properties(type.value)
    if (mode !== 'project') fields.unshift({ path: [], name: '整个值', type: type.value })
    if (mode === 'sort') fields = fields.filter((f) => sortable(f.type))
    path.innerHTML = fields
      .map((f) => option(JSON.stringify(f.path), f.name + ' ' + typeName(f.type), JSON.stringify(c.path)))
      .join('')
    if (op) {
      path.onchange = () => {
        op.innerHTML = operators(ops, fields[path.selectedIndex].type, op.value || c.op)
      }
      path.onchange()
    }
  }
  if (mode === 'project') {
    for (const opt of [...type.options]) if (!properties(opt.value).length) opt.remove()
  }
  type.onchange()
  el.read = () => {
    if (!path.value) throw Error('请选择有效的属性')
    return {
      itemType: type.value,
      path: JSON.parse(path.value),
      ...(op ? { op: op.value } : {}),
      ...(mode === 'sort' ? { descending: el.querySelector('[name=order]').value === 'desc' } : {}),
    }
  }
}
