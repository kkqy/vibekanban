import { button, esc, field, input, select, option, uid } from './ui.js'

const shortProtocol = { responses: 'Responses', openai: 'Chat', anthropic: 'Messages', gemini: 'Gemini' }

export function routeLabel({ protocol, clientProtocol }) {
  return clientProtocol
    ? '按次转接 ' + shortProtocol[clientProtocol] + ' → ' + shortProtocol[protocol]
    : '原生直连 ' + shortProtocol[protocol]
}

const fields = {
  codex: [['reasoningEffort', '推理强度']],
  claude: [
    ['haikuModel', 'Haiku 模型'],
    ['sonnetModel', 'Sonnet 模型'],
    ['opusModel', 'Opus 模型'],
    ['subagentModel', '子代理模型'],
    ['fallbackModel', '备用模型', '主模型过载时使用。'],
  ],
  gemini: [['investigatorModel', '代码库调查模型']],
  opencode: [['smallModel', '轻量模型', '1.x 用于轻量任务，2.x 用于生成会话标题。']],
}

const efforts = { minimal: '最低', low: '低', medium: '中', high: '高', xhigh: '特高', max: '最大', ultra: '超强' }
export const effortLabel = (id) => efforts[id] ? `${efforts[id]}（${id}）` : id

export function effortField(selected, label = 'Codex 推理强度', inherited = '自动') {
  const choices = option('', inherited) + Object.keys(efforts).map((id) => option(id, effortLabel(id), selected)).join('')
  return select('reasoningEffort', label, choices, 'data-model-option', '可用档位以实际模型为准。')
}

// 只合并当前客户端支持的非空字段。每一项可以独立跟随下一级设置。
export function modelOptions(provider, ...sources) {
  const values = {}
  for (const [key] of fields[provider] || []) {
    for (const source of sources) {
      if (source?.[key]) {
        values[key] = source[key]
        break
      }
    }
  }
  return values
}

export function modelSummary(provider, values) {
  return (fields[provider] || [])
    .filter(([key]) => values?.[key])
    .map(([key, label]) => label + ' ' + (key === 'investigatorModel' && values[key] === 'inherit' ? '跟随主模型' : values[key]))
    .join('，')
}

// 代理、启动方案和供应商按客户端共用一组控件。占位提示只展示继承值。
export function modelFields(provider, value, title = '主模型', sharedList) {
  const list = sharedList || uid()
  const attrs = `list="${list}" spellcheck="false"`
  const main = input('model', title, value.model, attrs + ' placeholder="跟随默认"')
  const extras = (fields[provider] || []).map(([key, label, help]) => {
    const saved = value.modelOptions?.[key]
    if (key === 'reasoningEffort') return effortField(saved, label, '跟随模型目录')
    const action = key === 'investigatorModel'
      ? `<small>${button('follow-main-model', '跟随主模型', '', 'text-btn')}　仅接入供应商时生效</small>`
      : ''
    return field(key, label, `<input value="${esc(saved)}" ${attrs} data-model-option placeholder="自动">${action}`, help)
  })
  return `<div class="two-col model-fields">${main}${extras.join('')}</div>` +
    (sharedList ? '' : `<datalist id="${list}"></datalist><small class="model-info" hidden></small>`)
}

export function readModelFields(host) {
  const result = { model: host.querySelector('[name=model]').value.trim() }
  for (const field of host.querySelectorAll('[data-model-option]')) {
    if (field.closest('.field').hidden) continue
    const value = field.value.trim()
    if (value) {
      result.modelOptions ??= {}
      result.modelOptions[field.name] = value
    }
  }
  return result
}
