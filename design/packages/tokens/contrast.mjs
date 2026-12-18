import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import * as radix from '@radix-ui/colors'

const { base, role, semantic } = JSON.parse(readFileSync(new URL('./tokens.json', import.meta.url)))
const source = { ...base, role, ...semantic, color: { ...base.color, ...semantic.color } }
function luminance(hex) {
  assert.match(hex, /^#[\da-f]{6}$/i)
  const [r, g, b] = hex.slice(1).match(/../g).map(pair => {
    const c = parseInt(pair, 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

const exported = JSON.parse(readFileSync(new URL('./values.json', import.meta.url)))
const css = readFileSync(new URL('./tokens.css', import.meta.url), 'utf8')
const surfaces = Object.keys(semantic.color.surface)
  .filter(key => /^(canvas|level-|field-|control|selected|overlay)/.test(key))
  .map(key => 'color.surface.' + key)
const tinted = ['color.state.decision.subtle', 'color.accent.subtle', 'color.highlight.bg',
  'color.alarm.high.subtle', 'color.alarm.medium.subtle', 'color.alarm.low.subtle',
  'diff.added.bg', 'diff.removed.bg', 'diff.added.emphasis', 'diff.removed.emphasis']
const failures = new Set()
for (const mode of ['light', 'dark']) {
  function resolve(path) {
    if (path.startsWith('docs.')) return exported[mode][path]
    const [tier, scale, step] = path.split('.')
    if (tier === 'palette') return radix[scale + (mode === 'dark' ? 'Dark' : '')][scale + step]
    const value = path.split('.').reduce((group, key) => group[key], source).$value
    return value.startsWith('{') ? resolve(value.slice(1, -1)) : value
  }
  function check(name, backgrounds, minimum) {
    const fg = luminance(resolve(name))
    for (const background of backgrounds) {
      const bg = luminance(resolve(background))
      const ratio = (Math.max(fg, bg) + 0.05) / (Math.min(fg, bg) + 0.05)
      if (ratio < minimum) failures.add(name + ' on ' + background + ' in ' + mode + ': ' + ratio.toFixed(2))
    }
  }
  function visit(group, prefix = '') {
    for (const [key, token] of Object.entries(group)) {
      const name = key === '$root' ? prefix.slice(0, -1) : prefix + key
      if (key.startsWith('$') && key !== '$root') continue
      if (!('$value' in token)) {
        visit(token, name + '.')
        continue
      }
      if (name.startsWith('docs.')) {
        const alias = mode === 'light' ? token.$light ?? token.$value : token.$value
        assert.match(alias, /^\{(?!docs\.|palette\.)[\w.-]+\}$/, name)
        const target = alias.slice(1, -1)
        assert.ok(target in exported[mode], target)
        assert.deepEqual(exported[mode][name], exported[mode][target], name)
        assert.ok(css.includes('--afakt-' + name.replaceAll('.', '-') + ': '), name)
        if (name.startsWith('docs.diagram.')) {
          assert.match(target, /^color\.(fg|border|surface|accent|chart\.series)\./)
          const colors = exported[mode]
          for (const [key, value] of Object.entries(colors)) {
            if (/^(palette\.violet\.|role\.alarm-)/.test(key)) assert.notEqual(colors[name], value, name)
          }
        }
        continue
      }
      const text = /^color\.(fg|link|syntax)\.|^color\.chart\.axis\.(label|title)$|\.(fg|fg-on-subtle|icon|on-solid|placeholder|helper|invalid-text|mark)$/.test(name)
      const outline = /^color\.border\.|\.(border(-hover|-disabled|-invalid)?|ring|focus-inset|track-on|track-off)$/.test(name)
      if (!text && !outline) continue
      let backgrounds = [...surfaces, ...tinted]
      if (name.endsWith('.on-solid')) backgrounds = [prefix + 'solid']
      else if (/inverse|on-solid-disabled|focus-inset|^button\.armed\.fg|^toggle\.mark/.test(name)) backgrounds = ['color.surface.inverse']
      else if (name === 'color.quality.invalid.fg') backgrounds = ['color.quality.invalid.bg']
      else if (name === 'color.highlight.fg') backgrounds = ['color.highlight.bg']
      check(name, backgrounds, text ? 4.5 : 3)
    }
  }
  visit(semantic)
  for (const kind of ['note', 'tip', 'caution', 'danger', 'success', 'default']) {
    const badge = 'docs.badge.' + kind
    check(badge + '.fg', [badge + '.bg'], 4.5)
    if (kind === 'default') continue
    const callout = 'docs.callout.' + kind
    check(callout + '.fg', [callout + '.bg'], 4.5)
    check(callout + '.icon', [callout + '.bg'], 3)
  }
  check('toggle.thumb', ['toggle.track-off', 'toggle.track-on'], 3)
}
assert.equal(failures.size, 0, [...failures].join('\n'))
