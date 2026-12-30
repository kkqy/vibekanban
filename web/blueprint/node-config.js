import { state as S, option, input, select, check, targetNames } from '../ui.js'
import { valueEditor, fieldsEditor, typeChoices, typeName } from '../fields.js'
import { properties, operationTarget } from './document.js'
import { moduleFields } from '../modules.js'
import { commandEditor } from '../modules/command.js'
import { templateEditor, toolEditor } from './call-config.js'
import {
  routeEditor, arrayPropertyEditor, fixedOptions, changeEventDefinition,
  list, typed, shapeTypes, nodeDefinition,
} from './options.js'

// 已保存的节点只读自身配置。菜单预设仅在新建时使用。
export function nodeConfig({ kind, config }) {
  const c = config || {}
  const el = document.createElement('div')
  el.className = 'stack'
  const readFields = (html) => {
    el.innerHTML = html
    const fields = [...el.querySelectorAll('input, select')]
    el.read = () => Object.fromEntries(fields.map((s) => [s.name, s.value]))
  }
  const definition = nodeDefinition(kind)
  if (definition?.moduleId && !definition.editor) {
    readFields(moduleFields(definition.configFields || [], c))
    return el
  }
  const choice = (key, label) => select(key, label, fixedOptions(kind, key, c[key]))
  const event = changeEventDefinition(kind)
  if (event) {
    const statuses = event.filters.map(({ key, label }) => choice(key, label)).join('')
    readFields(
      choice('source', '来源') +
        (event.filters.length === 2 ? '<div class="two-col">' + statuses + '</div>' : statuses)
    )
    return el
  }
  const target = operationTarget(kind)
  if (target) {
    const operations = S.catalog.operations.filter(o => o.target === target)
    readFields(select('operationId', targetNames[target] + '操作', list(operations, c.operationId), 'required'))
    return el
  }
  if (definition?.configSchema.type) {
    readFields(choice('type', kind.startsWith('compare.') ? '比较值类型' : '数值类型'))
    return el
  }
  switch (definition?.editor || kind) {
    case 'call.return':
      readFields(select('operationId', '返回结果的操作',
        S.catalog.operations.map(o => option(o.id, targetNames[o.target] + '操作 · ' + o.name, c.operationId)).join(''),
        'required', '选择启动本次调用的操作。每个输出都需要提供值。'))
      break
    case 'project.command':
      commandEditor(el, c)
      break
    case 'text.format':
    case 'agent.call':
    case 'session.continue':
      templateEditor(el, kind, c)
      break
    case 'mcp.call':
      if (definition?.problem) {
        el.textContent = definition.problem + '，现有工具签名将保留。'
        el.read = () => c
      } else toolEditor(el, c)
      break
    case 'agent.profile':
      readFields(select('profileId', '代理配置', list(S.profiles, c.profileId), 'required'))
      break
    case 'ui.show':
      readFields(choice('format', '展示格式'))
      break
    case 'ui.input': {
      const fields = fieldsEditor(c.fields, '回答字段', { allowWired: false })
      el.append(fields)
      el.read = () => ({ fields: fields.read() })
      break
    }
    case 'ui.choose.multiple': {
      el.innerHTML =
        select('itemType', '候选项类型', typeChoices(c.itemType, false)) +
        '<div class="two-col">' +
        input('min', '最少选择', c.min ?? 1, 'type="number" min="0" required') +
        input('max', '最多选择', c.max ?? '', 'type="number" min="0" placeholder="全部"') +
        '</div>'
      const type = el.querySelector('select'),
        min = el.querySelector('[name=min]'),
        max = el.querySelector('[name=max]')
      el.read = () => ({
        itemType: type.value,
        min: min.valueAsNumber,
        ...(max.value ? { max: max.valueAsNumber } : {}),
      })
      break
    }
    case 'ui.choose.single':
      readFields(select('itemType', '候选项类型', typeChoices(c.itemType, false)))
      break
    case 'fork':
    case 'switch':
    case 'pick':
    case 'ui.buttons':
      routeEditor(el, kind, c)
      break
    case 'gate':
      el.innerHTML = check('open', '初始状态为打开', c.open)
      el.read = () => ({ open: el.querySelector('input').checked })
      break
    case 'array.find':
    case 'array.findIndex':
    case 'array.filter':
    case 'array.sort':
    case 'array.remove':
    case 'array.contains':
    case 'array.unique':
    case 'array.diff':
    case 'array.intersect':
    case 'array.project':
      arrayPropertyEditor(el, kind, c)
      break
    case 'foreach':
    case 'array.at':
    case 'array.removeAt':
    case 'array.append':
    case 'array.slice':
    case 'array.count':
      readFields(select('itemType', '元素类型', typeChoices(c.itemType, false)))
      break
    case 'array.make':
    case 'array.merge':
    case 'coalesce':
    case 'text.concat':
    case 'join': {
      el.innerHTML =
        (kind.startsWith('array.')
          ? select('itemType', '元素类型', typeChoices(c.itemType, false))
          : kind === 'coalesce'
            ? select('type', '数据类型', typeChoices(c.type))
            : '') +
        input(
          'count',
          kind === 'join' ? '汇合输入数' : '输入数量',
          c.count,
          'type="number" min="1" required'
        )
      const type = el.querySelector('select')
      el.read = () => ({
        count: el.querySelector('input').valueAsNumber,
        ...(type ? { [type.name]: type.value } : {}),
      })
      break
    }
    case 'constant': {
      el.innerHTML = select('dataType', '常量类型', typeChoices(c.type, true, false)) + '<div class="slot"></div>'
      const sel = el.querySelector('select')
      let editor
      sel.onchange = () => {
        editor = valueEditor(sel.value, sel.value === c.type ? c.value : undefined, '常量值', {
          multiline: sel.value === 'text',
        })
        el.querySelector('.slot').replaceChildren(editor)
      }
      sel.onchange()
      el.read = () => ({ type: sel.value, value: editor.read() })
      break
    }
    case 'field': {
      el.innerHTML = select('object', '对象类型', typed(shapeTypes(), c.of)) + select('path', '属性', '')
      const [type, pick] = el.querySelectorAll('select')
      type.onchange = () => {
        pick.innerHTML = properties(type.value)
          .map((f) =>
            option(JSON.stringify(f.path), f.name + ' ' + typeName(f.type), JSON.stringify(c.path))
          )
          .join('')
      }
      type.onchange()
      el.read = () => ({ of: type.value, path: JSON.parse(pick.value) })
      break
    }
    case 'struct.make':
      readFields(
        select(
          'type',
          '结构体',
          typed(
            shapeTypes().filter((t) => !['task', 'document', 'artifact'].includes(t)),
            c.type
          )
        )
      )
      break
    case 'empty':
      readFields(select('type', '检查类型', typeChoices(c.type)))
      for (const opt of [...el.querySelector('select').options])
        if (opt.value !== 'text' && !opt.value.endsWith('[]')) opt.remove()
      break
    case 'equals':
    case 'compare.ne':
    case 'provided':
    case 'select':
    case 'debug.log':
    case 'debug.break':
      readFields(select('type', kind === 'select' ? '输出类型' : '数据类型', typeChoices(c.type)))
      break
    case 'convert':
      readFields(
        select('of', '输入类型', typeChoices(c.of, true, false)) +
          select('type', '目标类型', typeChoices(c.type, true, false)) +
          '<small>结构体和数组转为文本时生成 JSON。将 JSON 文本转入结构体时使用字段标识。</small>'
      )
      break
    default:
      el.read = () => c
  }
  return el
}
