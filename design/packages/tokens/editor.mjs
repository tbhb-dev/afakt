import { copyFileSync, readFileSync, writeFileSync } from 'node:fs'

const read = file => JSON.parse(readFileSync(file))
const values = read('values.json')
const workbench = read('workbench.json')
const scopes = read('scopes.json')
const semantic = {
  comment: ['comment'],
  string: ['string', 'regexp', 'stringLiteral'],
  number: ['number', 'numberLiteral', 'customLiteral'],
  keyword: ['keyword', 'newOperator'],
  punctuation: ['operator'],
  type: ['namespace', 'type', 'struct', 'class', 'interface', 'enum', 'typeParameter'],
  function: ['function', 'method', 'macro'],
  variable: ['member', 'variable', 'parameter', 'property', 'enumMember', 'event', 'label'],
  attribute: ['decorator'],
}

copyFileSync('editor-package.json', 'extension/package.json')
for (const { label, path, uiTheme } of read('editor-package.json').contributes.themes) {
  const type = uiTheme === 'vs' ? 'light' : 'dark'
  const color = key => values[type]['editor.' + key]
  const colors = {}
  for (const [key, ids] of Object.entries(workbench)) {
    for (const id of ids) colors[id] = color(key)
  }
  const tokenColors = Object.entries(scopes).map(([name, scope]) => ({
    name, scope, settings: { foreground: color('syntax.' + name) },
  }))
  const semanticTokenColors = {}
  for (const [key, types] of Object.entries(semantic)) {
    for (const id of types) semanticTokenColors[id] = color('syntax.' + key)
  }
  const theme = { name: label, type, colors, tokenColors, semanticHighlighting: true, semanticTokenColors }
  writeFileSync('extension/' + path, JSON.stringify(theme, null, 2) + '\n')
}
