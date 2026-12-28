// 只在维护内置参数表时执行。输入为从 https://models.dev/api.json 下载的原始文件。
// 仅摘取支持文本对话的原厂模型参数。运行中的看板不会把模型名称发送给 models.dev。
import { readFileSync, writeFileSync } from 'node:fs'

const providers = JSON.parse(readFileSync(process.argv[2], 'utf8'))
const catalog = new Map()
for (const provider of [
  'openai', 'anthropic', 'google', 'deepseek', 'moonshotai', 'moonshotai-cn', 'zai', 'zhipuai',
  'alibaba', 'minimax', 'mistral', 'xai', 'stepfun', 'cohere',
]) {
  for (const [id, model] of Object.entries(providers[provider].models)) {
    if (!model.modalities?.output.includes('text') || !model.limit?.context || catalog.has(id)) continue
    const efforts = model.reasoning_options?.find((o) => o.type === 'effort')?.values
    catalog.set(id, {
      contextWindow: model.limit.context,
      maxOutputTokens: model.limit.output || undefined,
      reasoning: model.reasoning,
      reasoningEffort: model.reasoning && efforts?.includes('medium') ? 'medium' : undefined,
    })
  }
}
const rows = [...catalog.keys()].sort().map((id) => '  ' + JSON.stringify(id) + ': ' + JSON.stringify(catalog.get(id)))
writeFileSync(new URL('../internal/agent/model_catalog.json', import.meta.url), '{\n' + rows.join(',\n') + '\n}\n')
