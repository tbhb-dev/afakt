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

const surfaces = Object.keys(semantic.color.surface)
  .filter(key => /^(canvas|level-|field-|control|selected|overlay)/.test(key))
  .map(key => 'color.surface.' + key)
const tinted = ['color.state.decision.subtle', 'color.accent.subtle', 'color.highlight.bg',
  'color.alarm.high.subtle', 'color.alarm.medium.subtle', 'color.alarm.low.subtle',
  'diff.added.bg', 'diff.removed.bg', 'diff.added.emphasis', 'diff.removed.emphasis']
const failures = new Set()
for (const mode of ['light', 'dark']) {
  function resolve(path) {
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
      const name = prefix + key
      if (key.startsWith('$')) continue
      if (!('$value' in token)) {
        visit(token, name + '.')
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
  check('toggle.thumb', ['toggle.track-off', 'toggle.track-on'], 3)
}
assert.equal(failures.size, 0, [...failures].join('\n'))
