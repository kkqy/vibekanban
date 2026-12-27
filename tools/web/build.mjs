// 仅在更新前端依赖时构建。Go 编译和用户运行时不需要 Node。
import { build } from 'esbuild'
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'

const modules = {
  graph: "export {Graph, Selection, MiniMap} from '@antv/x6'",
  markdown: "export {default} from 'markdown-it'",
}
const packages = new Set()
for (const [name, contents] of Object.entries(modules)) {
  const result = await build({
    stdin: { contents, resolveDir: process.cwd() },
    format: 'esm',
    bundle: true,
    minify: true,
    metafile: true,
    target: 'es2022',
    outfile: `../../web/vendor/${name}.js`,
  })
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
