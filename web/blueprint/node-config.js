import { state as S, option, input, select, check, targetNames } from '../ui.js'
import { valueEditor, fieldsEditor, typeChoices, typeName } from '../fields.js'
import { properties } from './document.js'
import { commandEditor, templateEditor, toolEditor } from './call-config.js'
import {
  routeEditor, predicateEditor, arrayPropertyEditor, options, fixedOptions, operators, list, typed, shapeTypes,
} from './options.js'

// 已保存的节点只读自身配置。菜单预设仅在新建时使用。
export function nodeConfig({ kind, config }) {
  const c = config || {}
  const el = document.createElement('div')
  el.className = 'stack'
  const selectFields = (html) => {
    el.innerHTML = html
    const fields = [...el.querySelectorAll('select')]
    el.read = () => Object.fromEntries(fields.map((s) => [s.name, s.value]))
  }
  const choice = (key, label) => select(key, label, fixedOptions(kind, key, c[key]))
  switch (kind) {
    case 'event.document':
      selectFields(
        choice('event', '事件') +
          choice('source', '来源') +
          '<small>若流程会回写同一文档，可将来源选为用户操作。</small>'
      )
      break
    case 'event.task': {
      selectFields(
        choice('event', '事件') +
          choice('source', '来源') +
          '<div class="two-col">' +
          choice('beforeStatus', '变更前状态') +
          choice('status', '变更后状态') +
          '</div>' +
          '<small>只在符合所有条件时触发。删除任务时按删除前的状态判断。</small>'
      )
      const event = el.querySelector('[name=event]')
      const before = el.querySelector('[name=beforeStatus]')
      const after = el.querySelector('[name=status]')
      event.onchange = () => {
        const added = event.value === 'task.added',
          removed = event.value === 'task.deleted'
        before.closest('.field').hidden = added
        after.closest('.field').hidden = removed
        if (added) before.value = ''
        if (removed) {
          before.value = before.value || after.value
          after.value = ''
        }
        for (const field of [before, after]) field.dispatchEvent(new Event('input', { bubbles: true }))
      }
      event.onchange()
      break
    }
    case 'event.operation':
    case 'operation.emit':
      selectFields(
        select(
          'operationId',
          '操作',
          S.catalog.operations
            .map((o) => option(o.id, targetNames[o.target] + ' ' + o.name, c.operationId))
            .join(''),
          'required'
        )
      )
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
      toolEditor(el, c)
      break
    case 'agent.profile':
      selectFields(select('profileId', '代理配置', list(S.profiles, c.profileId), 'required'))
      break
    case 'file.search':
      selectFields(choice('by', '搜索范围'))
      break
    case 'ui.diff':
      selectFields(choice('mode', '对比方式'))
      break
    case 'ui.show':
      selectFields(choice('format', '展示格式'))
      break
    case 'ui.input': {
      const fields = fieldsEditor(c.fields, '回答字段', true, false)
      el.append(fields)
      el.read = () => ({ fields: fields.read() })
      break
    }
    case 'ui.choose': {
      el.innerHTML =
        select('itemType', '候选项类型', typeChoices(c.itemType, false)) +
        check('multiple', '允许多选', c.multiple) +
        '<div class="two-col">' +
        input('min', '最少选择', c.min ?? 1, 'type="number" min="0" required') +
        input('max', '最多选择', c.max ?? '', 'type="number" min="0" placeholder="全部"') +
        '</div>'
      const type = el.querySelector('select'),
        multi = el.querySelector('[name=multiple]'),
        min = el.querySelector('[name=min]'),
        max = el.querySelector('[name=max]')
      multi.onchange = () => {
        el.querySelector('.two-col').hidden = min.disabled = max.disabled = !multi.checked
      }
      multi.onchange()
      el.read = () => ({
        itemType: type.value,
        multiple: multi.checked,
        ...(multi.checked
          ? { min: min.valueAsNumber, ...(max.value ? { max: max.valueAsNumber } : {}) }
          : {}),
      })
      break
    }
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
    case 'end':
      el.innerHTML = select(
        'endState',
        '分支结果',
        options({ success: '成功', failed: '失败' }, c.failed ? 'failed' : 'success')
      )
      el.read = () => ({ failed: el.querySelector('select').value === 'failed' })
      break
    case 'branch':
    case 'array.find':
    case 'array.filter':
      predicateEditor(el, kind, c)
      break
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
    case 'array.append':
    case 'array.slice':
    case 'array.count':
      selectFields(select('itemType', '元素类型', typeChoices(c.itemType, false)))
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
      selectFields(
        select(
          'type',
          '结构体',
          typed(
            shapeTypes().filter((t) => t !== 'task' && t !== 'document'),
            c.type
          )
        )
      )
      break
    case 'compare': {
      selectFields(select('type', '比较值类型', typeChoices(c.type)) + select('op', '比较方式', ''))
      const [type, op] = el.querySelectorAll('select')
      type.onchange = () => {
        op.innerHTML = operators(type.value, op.value || c.op)
      }
      type.onchange()
      break
    }
    case 'empty':
      selectFields(select('type', '检查类型', typeChoices(c.type)))
      for (const opt of [...el.querySelector('select').options])
        if (opt.value !== 'text' && !opt.value.endsWith('[]')) opt.remove()
      break
    case 'equals':
    case 'provided':
    case 'select':
    case 'debug.log':
    case 'debug.break':
      selectFields(select('type', kind === 'select' ? '输出类型' : '数据类型', typeChoices(c.type)))
      break
    case 'convert':
      selectFields(
        select('of', '输入类型', typeChoices(c.of, true, false)) +
          select('type', '目标类型', typeChoices(c.type, true, false)) +
          '<small>结构体和数组转为文本时生成 JSON。将 JSON 文本转入结构体时使用字段标识。</small>'
      )
      break
    case 'math':
    case 'between':
    case 'random':
      selectFields(choice('type', '数值类型') + (kind === 'math' ? choice('op', '运算') : ''))
      break
    default:
      el.read = () => c
  }
  return el
}
