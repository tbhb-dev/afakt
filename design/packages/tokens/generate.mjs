import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import * as radix from '@radix-ui/colors'

const { base, role, semantic } = JSON.parse(fs.readFileSync('tokens.json'))
// SHA-256 of JSON.stringify on the approved palette files, including alpha steps.
const hashes = {
  light: '33ffb170486133e2b43f197bcb392e0ce40c51df78b2dd92e039b34936f1031a',
  dark: 'ecb09cab2511a61ff7c6d7846080e9022cd556951818557f922c4a1ef6aec536',
}
function palette(mode) {
  const result = {}
  for (const name of 'slate cyan red amber plum blue teal iris brown grass sky indigo violet'.split(' ')) {
    const scale = result[name] = {}
    for (const alpha of ['', 'A']) {
      const colors = radix[name + (mode === 'dark' ? 'Dark' : '') + alpha]
      for (let i = 1; i <= 12; i++) {
        scale[alpha.toLowerCase() + i] = { $type: 'color', $value: colors[name + alpha + i] }
      }
    }
  }
  const digest = createHash('sha256').update(JSON.stringify({ palette: result })).digest('hex')
  assert.equal(digest, hashes[mode], mode + ' Radix palette')
  // Terminal-only scales sit outside the pinned application palette.
  for (const name of ['pink', 'yellow', 'gray']) {
    const colors = radix[name + (mode === 'dark' ? 'Dark' : '')]
    result[name] = {}
    for (const step of [11, 12]) {
      result[name][step] = { $type: 'color', $value: colors[name + step] }
    }
  }
  return result
}

function flatten(group, mode, prefix = '', values = {}) {
  for (const [key, item] of Object.entries(group)) {
    if (key.startsWith('$') && key !== '$root') continue
    const name = key === '$root' ? prefix.slice(0, -1) : prefix + key
    if ('$value' in item) values[name] = mode === 'light' ? item.$light ?? item.$value : item.$value
    else flatten(item, mode, name + '.', values)
  }
  return values
}
const property = name => '--afakt-' + name.replaceAll('.', '-')
const reference = /^\{([\w.-]+)\}$/
const styles = []
const resolved = {}
function block(mode) {
  const values = { ...flatten(base, mode), ...flatten({ palette: palette(mode), role }, mode), ...flatten(semantic, mode) }
  function resolve(name, stack = []) {
    assert(name in values, 'Missing ' + name)
    assert(!stack.includes(name), 'Circular alias ' + name)
    const value = values[name]
    const match = reference.exec(value)
    if (match) return resolve(match[1], [...stack, name])
    if (typeof value !== 'object') return value
    return Object.fromEntries(Object.entries(value).map(([field, alias]) =>
      [field, resolve(reference.exec(alias)[1], [...stack, name])]))
  }
  function css(value) {
    const match = reference.exec(value)
    if (!match) return value
    return 'var(' + property(match[1]) + ')'
  }
  resolved[mode] = Object.fromEntries(Object.keys(values).map(name => [name, resolve(name)]))
  const lines = ['  color-scheme: ' + mode + ';']
  for (const [name, value] of Object.entries(values)) {
    let output = css(value)
    if (name.startsWith('pattern.') && value !== 'none') {
      const [kind, angle, period, width] = value.split(' ')
      const ink = kind === 'dot' ? 'var(--afakt-color-surface-grid-pattern)' : 'var(--afakt-color-surface-disabled-pattern)'
      const line = degrees => 'repeating-linear-gradient(' + degrees + 'deg, ' + ink + ' 0 ' + width + 'px, transparent ' + width + 'px ' + period + 'px)'
      output = kind === 'dot' ? 'radial-gradient(' + ink + ' ' + width + 'px, transparent ' + width + 'px) 0 0 / ' + period + 'px ' + period + 'px'
        : kind === 'cross' ? line(angle) + ', ' + line(Number(angle) + 90) : line(angle)
    }
    if (typeof value === 'object') {
      const { fontWeight, fontSize, lineHeight, fontFamily, letterSpacing } = value
      output = css(fontWeight) + ' ' + css(fontSize) + '/' + css(lineHeight) + ' ' + css(fontFamily)
      if (mode === 'light') styles.push('.' + property(name).slice(2) + ' { font: var(' + property(name) + '); letter-spacing: ' + css(letterSpacing) + '; }')
    }
    if (name.startsWith('layout.breakpoint.') || name.startsWith('docs.breakpoint.')) {
      const width = resolve(name)
      if (mode === 'light') styles.push('@custom-media ' + property(name) + ' (min-width: ' + width + ');')
      output = width
    }
    lines.push('  ' + property(name) + ': ' + output + ';')
  }
  for (const part of ['control', 'panel']) {
    const cut = 'var(--afakt-shape-' + part + '-corner)'
    const far = 'calc(100% - ' + cut + ')'
    lines.push(`  --afakt-shape-${part}-clip: polygon(${cut} 0, 100% 0, 100% ${far}, ${far} 100%, 0 100%, 0 ${cut});`)
  }
  return ' {\n' + lines.join('\n') + '\n}\n'
}
const light = block('light')
const dark = block('dark')
fs.writeFileSync('values.json', JSON.stringify(resolved, null, 2) + '\n')
fs.writeFileSync('values.mjs', 'export const { light, dark } = ' + JSON.stringify(resolved, null, 2) + '\n')
fs.writeFileSync('tokens.css', ':root, [data-mode="light"]' + light +
  '@media (prefers-color-scheme: dark) {\n:root:not([data-mode="light"])' + dark +
  '}\n[data-mode="dark"]' + dark + styles.join('\n') + '\n')
