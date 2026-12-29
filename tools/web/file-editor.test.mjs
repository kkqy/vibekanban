import test from 'node:test'
import assert from 'node:assert/strict'
import { languageFor } from '../../web/vendor/editor/index.js'

test('项目内的特殊文件名和不同大小写可以加载对应的本地语言包', async () => {
  const files = {
    '页面.HTM': 'HTML', 'theme.css': 'CSS', 'index.mjs': 'JavaScript', 'index.d.ts': 'TypeScript',
    'app.jsx': 'JSX', 'app.TSX': 'TSX', 'server.go': 'Go', 'main.py': 'Python', 'Demo.java': 'Java',
    'a.c': 'C', 'a.hpp': 'C++', 'lib.rs': 'Rust', 'index.php': 'PHP', 'app.webmanifest': 'JSON',
    'config.yml': 'YAML', 'config.xml': 'XML', 'app.toml': 'TOML', '.env.local': 'INI',
    '.bashrc': 'Shell', 'setup.ps1': 'PowerShell', 'schema.sql': 'SQL', 'README.md': 'Markdown',
    'Dockerfile.dev': 'Dockerfile', Makefile: 'Makefile',
  }
  for (const [file, name] of Object.entries(files)) {
    const descriptor = languageFor('项目.v2/src/' + file)
    assert.equal(descriptor?.name, name, file)
    assert.ok((await descriptor.load()).language.parser, file)
  }
  assert.equal(languageFor('src/readme.txt'), null)
  assert.equal(languageFor('Makefile/无扩展名'), null)
})

test('网页内嵌的样式、脚本和 TSX 中的类型、标签都有各自的语法', async () => {
  const html = await languageFor('index.html').load()
  const tree = html.language.parser.parse('<style>h1{color:red}</style><script>const n=42</script>')
  assert.match(tree.toString(), /StyleSheet\(.*PropertyName/)
  assert.match(tree.toString(), /Script\(VariableDeclaration/)
  const tsx = await languageFor('page.tsx').load()
  const component = tsx.language.parser.parse('const n: number = 42; const el = <div>{n}</div>')
  assert.match(component.toString(), /TypeAnnotation.*JSXElement/)
})
