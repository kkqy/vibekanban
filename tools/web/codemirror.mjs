// 编辑器核心和语言扩展在同一次构建中共享 CodeMirror 实例。站点只按文件类型加载语言。
import { LanguageDescription, LanguageSupport, StreamLanguage } from '@codemirror/language'

export { Compartment, EditorState, StateEffect, Text } from '@codemirror/state'
export {
  EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter,
  drawSelection, dropCursor, rectangularSelection,
} from '@codemirror/view'
export {
  history, historyKeymap, defaultKeymap, indentWithTab, undo, redo, undoDepth, redoDepth, isolateHistory,
  selectAll, toggleComment, indentMore, indentLess,
} from '@codemirror/commands'
export {
  indentUnit, indentOnInput, bracketMatching, syntaxHighlighting, syntaxTree, foldGutter, foldKeymap, foldAll, unfoldAll,
} from '@codemirror/language'
export { autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete'
export { search, searchKeymap, gotoLine, openSearchPanel, highlightSelectionMatches } from '@codemirror/search'
export { classHighlighter } from '@lezer/highlight'
export { indentationMarkers } from '@replit/codemirror-indentation-markers'

const stream = mode => new LanguageSupport(StreamLanguage.define(mode))

// Makefile 的规则、变量和配方共用一行时，按出现的顺序逐个识别。
function makefile() {
  return stream({
    name: 'makefile',
    languageData: { commentTokens: { line: '#' } },
    token(input) {
      if (input.eatSpace()) return null
      if (input.match(/^#.*/)) return 'comment'
      if (input.match(/^\$(?:\([^)]+\)|\{[^}]+\}|.)/)) return 'variableName'
      if (input.match(/^(?:include|-include|export|override|ifdef|ifndef|ifeq|ifneq|else|endif|define|endef)\b/)) return 'keyword'
      if (input.match(/^[\w./%-]+(?=\s*[:+?!]?=)/)) return 'variableName.definition'
      if (input.match(/^[\w./%-]+(?=\s*:)/)) return 'labelName'
      if (input.match(/^[:+?!]?=|^::?/)) return 'operator'
      if (input.match(/^(?:"[^"]*"|'[^']*')/)) return 'string'
      if (input.match(/^\d+/)) return 'number'
      if (!input.eatWhile(/[\w./%-]/)) input.next()
      return null
    },
  })
}

const languages = [
  ['HTML', 'html htm', async () => (await import('@codemirror/lang-html')).html()],
  ['CSS', 'css', async () => (await import('@codemirror/lang-css')).css()],
  ['JavaScript', 'js mjs cjs', async () => (await import('@codemirror/lang-javascript')).javascript()],
  ['TypeScript', 'ts mts cts', async () => (await import('@codemirror/lang-javascript')).javascript({ typescript: true })],
  ['JSX', 'jsx', async () => (await import('@codemirror/lang-javascript')).javascript({ jsx: true })],
  ['TSX', 'tsx', async () => (await import('@codemirror/lang-javascript')).javascript({ jsx: true, typescript: true })],
  ['Go', 'go', async () => (await import('@codemirror/lang-go')).go()],
  ['Python', 'py pyw pyi', async () => (await import('@codemirror/lang-python')).python()],
  ['Java', 'java', async () => (await import('@codemirror/lang-java')).java()],
  ['C', 'c h', async () => (await import('@codemirror/lang-cpp')).cpp()],
  ['C++', 'cpp cc cxx hpp hh hxx', async () => (await import('@codemirror/lang-cpp')).cpp()],
  ['Rust', 'rs', async () => (await import('@codemirror/lang-rust')).rust()],
  ['PHP', 'php phtml', async () => (await import('@codemirror/lang-php')).php()],
  ['JSON', 'json jsonl webmanifest', async () => (await import('@codemirror/lang-json')).json()],
  ['YAML', 'yaml yml', async () => (await import('@codemirror/lang-yaml')).yaml()],
  ['XML', 'xml xsl xsd', async () => (await import('@codemirror/lang-xml')).xml()],
  ['TOML', 'toml', async () => stream((await import('@codemirror/legacy-modes/mode/toml')).toml)],
  ['INI', 'ini cfg properties env', async () => stream((await import('@codemirror/legacy-modes/mode/properties')).properties), /^\.env\./],
  ['Shell', 'sh bash zsh', async () => stream((await import('@codemirror/legacy-modes/mode/shell')).shell), /^\.(?:bashrc|bash_profile|zshrc|profile)$/],
  ['PowerShell', 'ps1 psd1 psm1', async () => stream((await import('@codemirror/legacy-modes/mode/powershell')).powerShell)],
  ['SQL', 'sql', async () => (await import('@codemirror/lang-sql')).sql()],
  ['Markdown', 'md markdown', async () => (await import('@codemirror/lang-markdown')).markdown({ codeLanguages: languages })],
  ['Dockerfile', 'dockerfile', async () => stream((await import('@codemirror/legacy-modes/mode/dockerfile')).dockerFile), /^(dockerfile|containerfile)(\.|$)/],
  ['Makefile', 'mk mak', async () => makefile(), /^(gnu)?makefile(\.|$)/],
].map(([name, extensions, load, filename]) => LanguageDescription.of({
  name, extensions: extensions.split(' '), alias: extensions.split(' '), filename, load,
}))

export function languageFor(path) {
  return LanguageDescription.matchFilename(languages, path.split('/').at(-1).toLowerCase())
}
