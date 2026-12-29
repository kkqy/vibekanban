// 仅在更新前端依赖或语言列表时构建。Go 编译和用户运行时不需要 Node。
import { build } from 'esbuild'
import { readFileSync, readdirSync, unlinkSync, writeFileSync } from 'node:fs'
import { basename } from 'node:path'

const modules = {
  graph: "export {Graph, Selection, MiniMap} from '@antv/x6'",
  markdown: "export {default} from 'markdown-it'",
  editor: "export * from './codemirror.mjs'",
}
const packages = new Set()
const editorDir = '../../web/vendor/editor'
for (const [name, contents] of Object.entries(modules)) {
  const result = await build({
    stdin: { contents, resolveDir: process.cwd() },
    format: 'esm',
    bundle: true,
    minify: true,
    metafile: true,
    target: 'es2022',
    // 补全模板中的空行和缩进以转义字符写入，避免被代码格式化工具清除。
    ...(name === 'editor'
      ? { splitting: true, outdir: editorDir, entryNames: 'index', supported: { 'template-literal': false } }
      : { outfile: `../../web/vendor/${name}.js` }),
  })
  // 语言包文件名带内容哈希。更新后只嵌入本次构建仍在引用的分块。
  if (name === 'editor') {
    const outputs = new Set(Object.keys(result.metafile.outputs).map(path => basename(path)))
    for (const file of readdirSync(editorDir))
      if (/-[A-Z0-9]{8}\.js$/.test(file) && !outputs.has(file)) unlinkSync(`${editorDir}/${file}`)
  }
  for (const path of Object.keys(result.metafile.inputs)) {
    const pkg = path.match(/^node_modules\/(?:@[^/]+\/)?[^/]+/)?.[0]
    if (pkg) packages.add(pkg)
  }
}
const notices = [...packages].sort().map((dir) => {
  const license = readdirSync(dir).find((s) => /^license/i.test(s))
  const { name, version } = JSON.parse(readFileSync(`${dir}/package.json`))
  return `${name} ${version}\n\n${readFileSync(`${dir}/${license}`, 'utf8').trim()}`
})
writeFileSync('../../web/vendor/LICENSES.txt', notices.join('\n\n-----\n\n') + '\n')
