import test from 'node:test'
import assert from 'node:assert/strict'
import { EditorState, history, undo, redo, indentUnit, languageFor } from '../../web/vendor/editor/index.js'
import { formatWithPrettier } from '../../web/file-prettier.js'

Object.defineProperty(globalThis, 'localStorage', { value: { getItem: () => null }, configurable: true })
const { formattingEdit, fileFormatter } = await import('../../web/file-format.js')
const parserFor = file => fileFormatter(file, languageFor(file)?.name)

test('格式化按文件类型加载本地插件，HTML 中的样式和脚本可以一起整理', async () => {
  for (const [file, source, expected] of [
    ['页面.htm', '<style>h1{color:red}</style><script>let n=2</script>', /color: red;[\s\S]*let n = 2;/],
    ['theme.css', 'a{padding:0}', /padding: 0;/],
    ['app.mjs', 'const n=3', /const n = 3;/],
    ['view.TSX', 'const n:number=2;const v=<b>{n}</b>', /n: number = 2;[\s\S]*<b>{n}<\/b>/],
    ['数据.json', '{"n":2,"items":[1]}', /^\{\n  "n": 2,/],
    ['README.md', '#   说明\n-   文字', /# 说明\n\n- 文字/],
    ['数据.yml', 'k:    value', /^k: value/],
  ]) {
    const state = EditorState.create({ doc: source, selection: { anchor: 3 } })
    const edit = await formattingEdit(state, parserFor(file), false, formatWithPrettier)
    const next = state.update(edit).state
    assert.match(next.doc.toString(), expected, file)
    assert.equal(await formattingEdit(next, parserFor(file), false, formatWithPrettier), undefined)
  }
  assert.equal(parserFor('code.go'), 'go')
  assert.equal(parserFor('数据.JSONL'), undefined)
  assert.equal(parserFor('说明.txt'), undefined)
})

test('反向选中代码保留外层缩进和两侧原文，撤销和重做均只占一步', async () => {
  const prefix = 'const a=1;\nif (a) {\n  '
  const fragment = 'if (a>0){log(a)}'
  const suffix = '\n}\nconst other=3;'
  const doc = prefix + fragment + suffix
  const selection = { anchor: prefix.length + fragment.length, head: prefix.length }
  let state = EditorState.create({ doc, selection, extensions: [history(), indentUnit.of('  ')] })
  const edit = await formattingEdit(state, 'babel', true, formatWithPrettier)
  state = state.update(edit).state
  const expected = 'if (a > 0) {\n    log(a);\n  }'
  assert.equal(state.doc.toString(), prefix + expected + suffix)
  assert.equal(state.selection.main.head, prefix.length)
  assert.equal(state.selection.main.anchor, prefix.length + expected.length)
  const target = { get state() { return state }, dispatch(tr) { state = tr.state } }
  undo(target)
  assert.equal(state.doc.toString(), doc)
  redo(target)
  assert.equal(state.doc.toString(), prefix + expected + suffix)
})

test('选区以外的分号和换行只保留一份，语法错误不会产生替换', async () => {
  const state = EditorState.create({ doc: 'let a=1;\n', selection: { anchor: 0, head: 7 } })
  const edit = await formattingEdit(state, 'babel', true, formatWithPrettier)
  assert.equal(state.update(edit).state.doc.toString(), 'let a = 1;\n')
  const invalid = EditorState.create({ doc: 'const x = ;' })
  await assert.rejects(formattingEdit(invalid, 'babel', false, formatWithPrettier), SyntaxError)
})

test('整理纯空白文档后光标回到文件开头', async () => {
  const state = EditorState.create({ doc: '  \n', selection: { anchor: 3 } })
  const next = state.update(await formattingEdit(state, 'babel', false, formatWithPrettier)).state
  assert.equal(next.doc.length, 0)
  assert.equal(next.selection.main.head, 0)
})

test('选中行内表达式、对象或网页嵌入代码时沿用其语法环境', async () => {
  for (const [file, prefix, snippet, suffix, expected] of [
    ['price.js', 'console.log(', 'sum(1,2)', ')', 'sum(1, 2)'],
    ['view.ts', 'const obj = ', '{x:1}', ';', '{ x: 1 }'],
    ['data.json', '{', '"n":1,', '"other":2}', '"n": 1,'],
    ['index.html', '<script>const a=', 'x+y', ';</script>', 'x + y'],
    ['index.html', '<style>', 'div{padding:0}', '</style>', 'div {\n  padding: 0;\n}'],
    ['items.yaml', 'list:\n  ', 'k:   v\n  n:  2', '\n', 'k: v\n  n: 2'],
  ]) {
    const state = EditorState.create({
      doc: prefix + snippet + suffix,
      selection: { anchor: prefix.length, head: prefix.length + snippet.length },
      extensions: [await languageFor(file).load()],
    })
    const edit = await formattingEdit(state, parserFor(file), true, formatWithPrettier)
    assert.equal(state.update(edit).state.doc.toString(), prefix + expected + suffix, file)
  }
})
