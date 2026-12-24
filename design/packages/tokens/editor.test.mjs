import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import Color from 'colorjs.io'

const read = file => JSON.parse(readFileSync(new URL(file, import.meta.url)))
const values = read('values.json')
const themes = read('extension/package.json').contributes.themes
assert.deepEqual(themes.map(t => t.uiTheme), ['vs', 'vs-dark'])

// VS Code 1.151.0 (b0a88f1). Pin the sorted key sets independently of
// grouping: 467 literals, 17 unresolved roots and 28 explicit overrides.
const digest = keys => createHash('sha256').update(keys.sort().join('\n')).digest('hex')
const errors = new Set([
  'activityErrorBadge.foreground', 'editorError.foreground', 'editorMarkerNavigationError.background',
  'editorOverviewRuler.errorForeground', 'errorForeground', 'inputValidation.errorBorder',
  'list.errorForeground', 'minimap.errorHighlight', 'statusBarItem.errorForeground',
  'terminalCommandDecoration.errorBackground',
])
const warnings = new Set([
  'activityWarningBadge.foreground', 'editorMarkerNavigationWarning.background',
  'editorWarning.foreground', 'inputValidation.warningBorder', 'list.warningForeground',
  'statusBarItem.warningForeground',
])

// colorjs.io's contrast and distance ignore alpha, so take opaque colors only.
function opaque(hex) {
  assert.match(hex, /^#[\da-f]{6}$/i)
  return new Color(hex)
}

function distinguish(mode, entries) {
  // Allow a 50% margin over the CSS Color 4 just-noticeable OKLab
  // distance (0.02) because small glyphs offer less area than swatches.
  const minimum = 0.03
  for (const [i, [id, color]] of entries.entries()) {
    for (const [other, value] of entries.slice(i + 1)) {
      const distance = opaque(color).distance(opaque(value), 'oklab')
      assert(distance >= minimum, mode + ' ' + id + ' vs ' + other + ': ' + distance)
    }
  }
}

function aliases(group) {
  for (const token of Object.values(group)) {
    if (!('$value' in token)) aliases(token)
    else for (const alias of [token.$value, token.$light ?? token.$value]) {
      assert.match(alias, /^\{[\w.-]+\}$/)
    }
  }
}
aliases(read('tokens.json').semantic.editor)

for (const { path, uiTheme } of themes) {
  const mode = uiTheme === 'vs' ? 'light' : 'dark'
  const { colors, tokenColors, semanticTokenColors, type } = read('extension/' + path)
  assert.equal(type, mode)
  assert.equal(digest(Object.keys(colors)), 'db496a641df53b3d617026941b015f0c6fc113c3d67079cf587377a67f73fd4a')
  assert.equal(digest(tokenColors.flatMap(t => t.scope)), '3de9843ff7cff0e8ad0898ab8544894eddb5d2a2824645480bc80d00fb66e68f')
  assert.equal(digest(Object.keys(semanticTokenColors)), 'e4d9389d1e671b2effa65d8d591cfd6f66ffb2c54e465612ae9c849b5bcd2c8b')
  const v = values[mode]
  const palette = re => new Set(Object.entries(v).filter(([k]) => re.test(k)).map(([, color]) => color))
  const forbidden = palette(/^palette\.(violet|iris)\./)
  const alarms = palette(/^role\.alarm-/)
  // The published palette must contain only the 13 pinned scales, including alpha steps.
  assert.equal(Object.keys(v).filter(key => key.startsWith('palette.')).length, 13 * 24)
  // ANSI slots carry application output, so none can signal an editor alarm.
  // Keep all 16 values distinct even where the palette lacks a matching hue.
  const indigo = palette(/^palette\.indigo\./)
  const ansi = Object.entries(colors).filter(([id]) => id.startsWith('terminal.ansi'))
  assert.equal(new Set(ansi.map(([, color]) => color)).size, 16)
  // Terminal output can mix normal and bright hues on the same line.
  distinguish(mode, ansi.filter(([id]) => !/(Black|White)$/.test(id)))
  const syntax = Object.fromEntries(tokenColors.map(t => [t.name, t.settings.foreground]))
  // Keywords and functions intentionally share blue. Both need to
  // stand apart from literals, types and ordinary identifiers.
  for (const role of ['keyword', 'function']) {
    const roles = [role, 'string', 'number', 'type', 'variable']
    for (const source of [syntax, semanticTokenColors]) {
      distinguish(mode, roles.map(name => [name, source[name]]))
    }
  }
  for (const roles of [['tag', 'attribute', 'string'], ['inserted', 'deleted'], ['heading', 'link']]) {
    distinguish(mode, roles.map(name => [name, syntax[name]]))
  }
  for (const id of errors) assert.equal(colors[id], v['color.alarm.high.fg'], id)
  for (const id of warnings) assert.equal(colors[id], v['color.alarm.medium.fg'], id)
  for (const id of ['editorInfo.foreground', 'editorHint.foreground']) assert.equal(colors[id], v['color.accent.fg'])
  // Check ordinary ink against all workbench surfaces, including diff spans.
  // Badges invert polarity and ANSI is drawn on the terminal canvas.
  function composite(color) {
    if (color.length === 7) return color
    const alpha = parseInt(color.slice(7), 16) / 255
    return '#' + [1, 3, 5].map(i => {
      const channel = hex => parseInt(hex.slice(i, i + 2), 16)
      const mixed = alpha * channel(color) + (1 - alpha) * channel(colors['editor.background'])
      return Math.round(mixed).toString(16).padStart(2, '0')
    }).join('')
  }
  const surfaces = new Set(Object.entries(colors)
    .filter(([id]) => /background$/i.test(id) &&
      !/^(activityBarBadge|badge|profileBadge|terminalCommandDecoration|editorMarkerNavigation\w+\.background|editorGutter|progressBar|scrollbarSlider|minimapSlider|editor(Indent|BracketPair)Guide)/.test(id))
    .map(([, color]) => composite(color)))
  function contrast(id, color, background) {
    const ratio = opaque(background).contrast(opaque(color), 'WCAG21')
    assert(ratio >= 4.5, mode + ' ' + id + ' on ' + background + ': ' + ratio)
  }
  function check(id, color) {
    assert.match(color, /^#[\da-f]{6}([\da-f]{2})?$/i)
    assert(!forbidden.has(color), id)
    if (!errors.has(id) && !warnings.has(id)) assert(!alarms.has(color), id)
    if (id.startsWith('terminal.ansi')) {
      if (id.endsWith('Magenta')) assert(indigo.has(color), id)
      return contrast(id, color, colors['terminal.background'])
    }
    if (/^(activityBarBadge|badge|profileBadge)\.foreground$/.test(id)) {
      return contrast(id, color, colors[id.replace('foreground', 'background')])
    }
    if (/background\d*$|border(color|top)?$|outline$|shadow$|opacity$|^inlineChatDiff\./i.test(id)) return
    for (const bg of surfaces) contrast(id, color, bg)
  }
  for (const [id, color] of Object.entries(colors)) check(id, color)
  for (const { name, settings } of tokenColors) check('scope.' + name, settings.foreground)
  for (const [id, color] of Object.entries(semanticTokenColors)) check('semantic.' + id, color)
}
