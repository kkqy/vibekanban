import { formatWithPrettier } from './file-prettier.js'

self.onmessage = async ({ data, ports: [reply] }) => {
  try {
    reply.postMessage(await formatWithPrettier(data))
  } catch (err) {
    const at = err.loc?.start
    const error = at ? `请检查第 ${at.line} 行、第 ${at.column} 列附近的语法` : err.message.split('\n')[0]
    reply.postMessage({ error })
  }
}
