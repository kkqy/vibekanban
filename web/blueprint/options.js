import { state as S, uid, esc, input, select, option, button, iconButton } from '../ui.js'
import { definition, typeChoices, typeName } from '../fields.js'
import { properties } from './document.js'

export const mathNames = {
  add: '加法',
  sub: '减法',
  mul: '乘法',
  div: '除法',
  mod: '取余',
  pow: '幂',
  min: '最小值',
  max: '最大值',
  abs: '绝对值',
  round: '四舍五入',
  floor: '向下取整',
  ceil: '向上取整',
  trunc: '截去小数',
}
export const comparisons = {
  eq: '等于',
  ne: '不等于',
  lt: '小于',
  le: '小于等于',
  gt: '大于',
  ge: '大于等于',
  contains: '包含',
  starts: '开头是',
  ends: '结尾是',
}
export const options = (names, current) =>
  Object.entries(names)
    .map(([v, l]) => option(v, l, current))
    .join('')
export function operators(type, current) {
  return Object.entries(comparisons)
    .filter(([v]) => {
      if (type === 'text' || v === 'eq' || v === 'ne') return true
      return ['int', 'decimal'].includes(type) && ['lt', 'le', 'gt', 'ge'].includes(v)
    })
    .map(([v, l]) => option(v, l, current))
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
        '<span class="choice">其他</span></div>'
      hint.textContent = '按枚举成员生成分支，新增成员会随定义更新。'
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

function fieldOptions(type, current, mode) {
  const all = [{ path: [], name: '整个值', type }, ...properties(type)]
  return all
    .filter((f) => {
      if (mode === 'project') return f.path.length > 0
      if (mode === 'sort') return sortable(f.type)
      return true
    })
    .map((f) => option(JSON.stringify(f.path), f.name + ' · ' + typeName(f.type), JSON.stringify(current)))
    .join('')
}

// 判断使用每行的左值输入，筛选和查找使用当前元素。右侧比较值都可以再连线。
function conditionsEditor(host, c, element) {
  const branch = !element
  host.innerHTML =
    select('logic', '组合条件', options({ all: '全部满足', any: '满足任意一个' }, c.logic)) +
    '<div class="condition-rows stack"></div>' +
    button('add-condition', '添加条件', 'plus', 'btn compact') +
    '<small>在节点上填写比较值或连接数据。判断范围时可以组合上下限两个条件。</small>'
  const rows = host.querySelector('.condition-rows')
  function append(test = {}) {
    const row = document.createElement('div')
    row.className = 'condition-entry subfields stack'
    row.dataset.id = test.id || uid()
    row.innerHTML =
      `<div class="row spread"><b>条件</b>${iconButton('delete-condition', '移除条件', 'close')}</div>` +
      (branch ? select('left', '左值类型', typeChoices(test.type || 'text')) : '') +
      '<div class="two-col">' +
      select('path', '比较字段', '') +
      select('op', '比较方式', '') +
      '</div>'
    const type = row.querySelector('[name=left]') || element
    const path = row.querySelector('[name=path]')
    const op = row.querySelector('[name=op]')
    path.onchange = () => {
      const field = properties(type.value).find((f) => JSON.stringify(f.path) === path.value)
      op.innerHTML = operators(field?.type || type.value, op.value || test.op)
    }
    row.refresh = () => {
      path.innerHTML = fieldOptions(type.value, test.path)
      path.onchange()
    }
    if (branch) type.onchange = row.refresh
    row.querySelector('button').onclick = () => row.remove()
    rows.append(row)
    row.refresh()
  }
  host.querySelector('[data-do=add-condition]').onclick = () => append()
  if (c.conditions?.length) c.conditions.forEach(append)
  else append({ path: c.path })
  host.refresh = () => {
    for (const row of rows.children) row.refresh()
  }
  host.read = () => {
    if (!rows.childElementCount) throw Error('请添加条件')
    return {
      logic: host.querySelector('[name=logic]').value,
      conditions: [...rows.children].map((row) => ({
        id: row.dataset.id,
        ...(branch ? { type: row.querySelector('[name=left]').value } : {}),
        path: JSON.parse(row.querySelector('[name=path]').value),
        op: row.querySelector('[name=op]').value,
      })),
    }
  }
}

export function predicateEditor(el, kind, c) {
  const branch = kind === 'branch'
  el.innerHTML =
    (branch ? '' : select('itemType', '元素类型', typeChoices(c.itemType, false))) +
    select(
      'mode',
      '判断方式',
      options(
        { simple: branch ? '使用逻辑输入' : '字段或元素相等', advanced: '组合条件' },
        c.conditions?.length ? 'advanced' : 'simple'
      )
    ) +
    (branch ? '' : select('field', '比较字段', '')) +
    '<div class="conditions stack"></div>' +
    (kind === 'array.find'
      ? select(
          'result',
          '查找结果',
          options({ item: '第一个匹配项', index: '首个匹配下标，未找到时返回 -1' }, c.result)
        )
      : '')
  const item = el.querySelector('[name=itemType]')
  const mode = el.querySelector('[name=mode]')
  const field = el.querySelector('[name=field]')
  const tests = el.querySelector('.conditions')
  conditionsEditor(tests, c, item)
  mode.onchange = () => {
    tests.hidden = mode.value === 'simple'
    if (field) field.closest('.field').hidden = !tests.hidden
  }
  if (item) {
    item.onchange = () => {
      field.innerHTML = fieldOptions(item.value, c.path)
      tests.refresh()
    }
    item.onchange()
  }
  mode.onchange()
  el.read = () => ({
    ...(item ? { itemType: item.value } : {}),
    ...(mode.value === 'advanced' ? tests.read() : field ? { path: JSON.parse(field.value) } : {}),
    ...(kind === 'array.find' ? { result: el.querySelector('[name=result]').value } : {}),
  })
}

export function arrayPropertyEditor(el, kind, c) {
  const mode = kind.slice(6)
  el.innerHTML =
    select('itemType', '元素类型', typeChoices(c.itemType, false)) +
    (mode === 'remove'
      ? select('by', '移除方式', options({ value: '按值移除所有匹配项', index: '按下标移除一项' }, c.by))
      : '') +
    select('path', mode === 'project' ? '提取属性' : mode === 'sort' ? '排序依据' : '比较依据', '') +
    (mode === 'sort'
      ? select('order', '顺序', options({ asc: '升序', desc: '降序' }, c.descending ? 'desc' : 'asc'))
      : '')
  const type = el.querySelector('[name=itemType]')
  const path = el.querySelector('[name=path]')
  const by = el.querySelector('[name=by]')
  type.onchange = () => {
    path.innerHTML = fieldOptions(type.value, c.path, mode)
  }
  if (mode === 'project') {
    for (const opt of [...type.options]) if (!properties(opt.value).length) opt.remove()
  }
  type.onchange()
  if (by) {
    by.onchange = () => {
      path.closest('.field').hidden = by.value === 'index'
    }
    by.onchange()
  }
  el.read = () => {
    if (!path.value) throw Error('请选择有效的属性')
    return {
      itemType: type.value,
      path: by?.value === 'index' ? [] : JSON.parse(path.value),
      ...(by ? { by: by.value } : {}),
      ...(mode === 'sort' ? { descending: el.querySelector('[name=order]').value === 'desc' } : {}),
    }
  }
}
