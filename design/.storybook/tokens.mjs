import fs from 'node:fs'
const source = JSON.parse(fs.readFileSync('foundation/tokens.json'))
const tokens = source.tbhbdev
let props = {}
function css(v) {
  if (Array.isArray(v)) return v.map(css).join(', ')
  if (v.hex)
    return (
      v.hex +
      (v.alpha == null
        ? ''
        : Math.round(v.alpha * 255)
            .toString(16)
            .padStart(2, '0'))
    )
  if (v.unit) return v.value + v.unit
  if (v.color)
    return [v.offsetX, v.offsetY, v.blur, v.spread, v.color].map(css).join(' ')
  return String(v).replace(
    /\{([\w.-]+)\}/g,
    (_, key) => 'var(--' + key.replaceAll('.', '-') + ')',
  )
}
function walk(group, name) {
  if (group.$value != null) props[name] = group.$type === 'fontFamily'
    ? group.$value.map(face => face.includes(' ') ? JSON.stringify(face) : face).join(', ')
    : css(group.$value)
  else
    for (const [key, value] of Object.entries(group)) {
      if (key === '$root') walk(value, name)
      else if (!key.startsWith('$')) walk(value, name + '-' + key)
    }
}
walk(tokens ?? {}, 'tbhbdev')
for (const step of Object.keys(tokens.shape.chamfer)) {
  const cut = 'var(--tbhbdev-shape-chamfer-' + step + ')'
  const far = 'calc(100% - ' + cut + ')'
  props['tbhbdev-clip-' + step] = `polygon(${cut} 0, 100% 0, 100% ${far}, ${far} 100%, 0 100%, 0 ${cut})`
}
const styles = []
for (const [family, steps] of Object.entries(tokens.text)) {
  if (family === '$root') continue
  for (const step of Object.keys(steps)) {
    const name = 'tbhbdev-text-' + family + '-' + step
    const ref = key => 'var(--' + name + '-' + key + ')'
    props[name] = ref('weight') + ' ' + ref('size') + '/' + ref('leading') + ' ' + ref('family')
    const extra = family === 'label' ? 'text-transform: ' + ref('case') + ';'
      : family === 'data' ? 'font-variant-numeric: lining-nums tabular-nums;'
      : family === 'code' ? 'font-variant-ligatures: none;' : ''
    styles.push('.' + name + ' { font: var(--' + name + '); letter-spacing: ' + ref('tracking') + '; ' + extra + ' }')
  }
}
function block(selector) {
  return selector + ' {\n' + Object.entries(props).map(([k, v]) => '  --' + k + ': ' + v + ';').join('\n') + '\n}\n'
}
let output = block(':root')
const scale = Object.entries(props).filter(([key]) => /^tbhbdev-(text-|space-|density-)/.test(key))
for (const [name, theme] of Object.entries(source.$extensions['dev.tbhb.themes'])) {
  props = {}
  walk(theme.tbhbdev, 'tbhbdev')
  output += block('[data-theme="' + name + '"]')
}
// Recompute font shorthands inside each specimen even when the toolbar selects the other theme.
for (const name of ['sci-fi', 'cockpit']) {
  props = Object.fromEntries(scale)
  const theme = source.$extensions['dev.tbhb.themes'][name]?.tbhbdev
  if (theme) for (const group of ['text', 'space', 'density']) walk(theme[group], 'tbhbdev-' + group)
  output += block('.scale-' + name)
}
fs.writeFileSync('_lib/tokens.css', output + styles.join('\n') + '\n')
