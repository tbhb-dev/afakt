// The DTCG files give what tokens.json gives: the same computed value for every custom property
// and the same pixels for every color in Chromium, and the same exports.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR
const { browsersPath } = await import(pathToFileURL(join(runfiles, process.env.AFAKT_PLAYWRIGHT_HELPER)).href)
process.env.PLAYWRIGHT_BROWSERS_PATH = browsersPath(process.env.AFAKT_PLAYWRIGHT_BROWSERS)
const { chromium } = await import('playwright')

const read = file => readFileSync(new URL(file, import.meta.url), 'utf8')
const before = { css: read('tokens.css'), values: JSON.parse(read('values.json')) }
const after = { css: read('dtcg/tokens.css'), values: JSON.parse(read('dtcg/values.json')) }
const declared = css => [...new Set(css.match(/--afakt-[\w-]+(?=:)/g))]
const names = declared(before.css)
const property = id => '--afakt-' + id.replaceAll('.', '-')
const ids = Object.keys(before.values.light)
assert.deepEqual(names.toSorted(), ids.map(property).toSorted())

// The new source writes a zero length with its unit. These values may differ in that alone.
const zeroed = ['letter-spacing.0', 'corner.0', 'shadow.low', 'shadow.high', 'elevation.pinned',
  'elevation.overlay', 'notice.elevation', 'docs.shadow.md', 'docs.shadow.lg']
const withUnit = value => value.replace(/^0(?= |$)/, '0px')

// Terrazzo also declares the parts of each typography token.
const parts = ['font-family', 'font-size', 'font-weight', 'line-height', 'letter-spacing']
const typography = ids.filter(id => typeof before.values.light[id] === 'object').map(property)
const added = typography.flatMap(name => parts.map(part => name + '-' + part))
assert.deepEqual(declared(after.css).filter(name => !names.includes(name) && !added.includes(name)), [])

// The preferred scheme, data-mode on the root and data-mode on a nested element.
const contexts = [
  { name: 'light', scheme: 'light' },
  { name: 'dark by preference', scheme: 'dark' },
  { name: 'dark by attribute', scheme: 'light', root: 'dark' },
  { name: 'light by attribute under a dark preference', scheme: 'dark', root: 'light' },
  { name: 'dark inside light', scheme: 'light', nested: 'dark' },
  { name: 'light inside dark', scheme: 'light', root: 'dark', nested: 'light' },
  { name: 'light inside a root that is dark by preference', scheme: 'dark', nested: 'light' },
]

const attribute = mode => (mode ? `data-mode="${mode}"` : '')
const layout = `body { margin: 0 }
#swatches { display: grid; grid-template-columns: repeat(128, 8px); grid-auto-rows: 8px }
.white { background: white } .black { background: black } #swatches b { display: block; height: 100% }`

async function load(page, { css }, { root, nested }) {
  await page.setContent(`<!doctype html><html ${attribute(root)}><style>${css}</style><style>${layout}</style>
    <body><div id="target" ${attribute(nested)}><div id="swatches"></div></div>`)
}

// Computed values on the target. A color is over white and then over black in the screenshot.
async function render(page, source, context) {
  await load(page, source, context)
  const { values, colors, scheme } = await page.evaluate(names => {
    const style = getComputedStyle(document.getElementById('target'))
    const values = Object.fromEntries(names.map(name => [name, style.getPropertyValue(name).trim()]))
    const colors = names.filter(name => CSS.supports('color', values[name]))
    for (const background of ['white', 'black']) {
      for (const name of colors) {
        const cell = document.getElementById('swatches').appendChild(document.createElement('i'))
        cell.className = background
        cell.appendChild(document.createElement('b')).style.background = `var(${name})`
      }
    }
    return { values, colors, scheme: style.colorScheme }
  }, names)
  return { values, colors, scheme, image: await page.locator('#swatches').screenshot() }
}

// The colors whose pixels differ between two screenshots.
async function changedColors(page, colors, images) {
  const cells = await page.evaluate(async images => {
    const [a, b] = await Promise.all(images.map(async data => {
      const bitmap = await createImageBitmap(await (await fetch('data:image/png;base64,' + data)).blob())
      const canvas = new OffscreenCanvas(bitmap.width, bitmap.height).getContext('2d')
      canvas.drawImage(bitmap, 0, 0)
      return canvas.getImageData(0, 0, bitmap.width, bitmap.height)
    }))
    const changed = new Set()
    for (let i = 0; i < a.data.length; i++) {
      const pixel = i >> 2
      if (a.data[i] !== b.data[i]) changed.add(Math.floor(pixel / a.width / 8) * 128 + Math.floor((pixel % a.width) / 8))
    }
    return [...changed]
  }, images.map(image => image.toString('base64')))
  return [...new Set(cells.map(cell => colors[cell % colors.length]))]
}

const browser = await chromium.launch({ args: ['--force-color-profile=srgb'] })
try {
  const page = await browser.newPage()
  const problems = []
  const hexColors = Object.values(before.values.light).filter(value => /^#[\da-f]+$/i.test(value)).length
  for (const context of contexts) {
    await page.emulateMedia({ colorScheme: context.scheme })
    const old = await render(page, before, context)
    const now = await render(page, after, context)
    assert(old.colors.length >= hexColors && hexColors > 0, `${context.name}: ${old.colors.length} colors`)
    assert.deepEqual(now.colors, old.colors, context.name)
    // Each context is in the mode that its name says, on both sides.
    const mode = context.nested ?? context.root ?? context.scheme
    assert.deepEqual([old.scheme, now.scheme], [mode, mode], context.name)
    for (const id of ids) {
      const [a, b] = [old.values[property(id)], now.values[property(id)]]
      if (a !== b && !(zeroed.includes(id) && b === withUnit(a))) {
        problems.push(`${context.name}: ${property(id)} was ${a}, is ${b}`)
      }
    }
    if (!old.image.equals(now.image)) {
      const changed = await changedColors(page, old.colors, [old.image, now.image])
      problems.push(`${context.name}: the pixels differ: ${changed.join(', ')}`)
    }
    console.log(`${context.name}: ${names.length} properties, ${old.colors.length} colors`)
  }

  // The exports. A pattern was "kind angle period width" and is now the gradient that
  // tokens.css had, so the old style sheet has to compute both to the same value.
  for (const mode of ['light', 'dark']) {
    const [old, now] = [before.values[mode], after.values[mode]]
    for (const id of Object.keys(now).filter(id => !ids.includes(id))) problems.push(`${mode} export: ${id} is new`)
    await load(page, before, { root: mode })
    let patterns = 0
    for (const id of ids) {
      let expected = zeroed.includes(id) ? withUnit(old[id]) : old[id]
      if (typeof expected === 'object') {
        expected = { ...expected, letterSpacing: withUnit(expected.letterSpacing) }
      } else if (/^(line|cross|dot) /.test(expected)) {
        patterns++
        const [a, b] = await page.evaluate(([name, value]) => {
          const target = document.getElementById('target')
          target.style.setProperty('--probe', value)
          const style = getComputedStyle(target)
          return [style.getPropertyValue(name).trim(), style.getPropertyValue('--probe').trim()]
        }, [property(id), now[id]])
        if (a === b) continue
      }
      try {
        assert.deepEqual(now[id], expected)
      } catch {
        problems.push(`${mode} export: ${id} was ${JSON.stringify(old[id])}, is ${JSON.stringify(now[id])}`)
      }
    }
    assert.equal(patterns, 12, mode + ' patterns')
  }
  assert.deepEqual(problems, [])
} finally {
  await browser.close()
}
