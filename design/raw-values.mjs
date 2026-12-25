// Fail on a literal value where a token belongs. A declaration is exempt with a comment on its
// line, or alone on the line above it, reading "token-check: allow <reason>".
// Answers in agent-use cannot grant exemptions.
// Scanned: CSS files; TSX style props; style attributes and css fences in Markdown, MDX and HTML;
// style blocks and style attributes in Astro components; and in .mjs modules, string values of
// properties named for a CSS property (Expressive Code's styleOverrides, for one) and of
// assignments to element.style. A number in an .mjs object is data, such as a measured layout,
// so only strings count there, and template literals don't. HTML comments in Astro components are skipped.
// The arguments name the folders to scan, relative to design/.
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import postcss from 'postcss'
import { API } from 'typescript/unstable/sync'
import { SyntaxKind } from 'typescript/unstable/ast'
import { visitEachChild } from 'typescript/unstable/ast/visitor'
import { cases } from './raw-values.fixtures.mjs'

// Paths are relative to the repository root. Generated outputs are untracked and not listed.
const allowedPaths = [
  'design/packages/tokens/tokens.json', // base tokens
  'design/packages/tokens/generate.mjs',
  'rules/tokens/e2e/', // the token rule's test palettes
]
const allowedSuffixes = ['.svg'] // rendered D2 diagrams
const mark = 'token-check: allow'

const edges = ['', '-top', '-right', '-bottom', '-left', '-block', '-block-start', '-block-end', '-inline', '-inline-start', '-inline-end']
const corners = ['', '-top-left', '-top-right', '-bottom-left', '-bottom-right', '-start-start', '-start-end', '-end-start', '-end-end']
const sizes = ['width', 'height', 'inline-size', 'block-size'].flatMap((p) => ['', 'min-', 'max-'].map((m) => m + p))
// L: length units. C: colors. M: durations and easing. Z: a number other than 0.
// N: a number other than 0 or 1. S: anything not in `always`.
// Hex and color functions fail in any property; named colors only where a color goes.
const flags = new Map()
function flag(letters, props) {
  for (const prop of props) flags.set(prop, (flags.get(prop) ?? '') + letters)
}
flag('L', [
  ...['padding', 'margin'].flatMap((p) => edges.map((e) => p + e)),
  ...['inset-block', 'inset-inline', 'inset-block-start', 'inset-block-end', 'inset-inline-start', 'inset-inline-end'],
  'inset', 'top', 'right', 'bottom', 'left', 'gap', 'row-gap', 'column-gap', ...sizes, 'flex-basis',
  ...corners.map((c) => 'border' + c + '-radius'), ...edges.map((e) => 'border' + e + '-width'),
  'outline-width', 'outline-offset', 'font-size', 'letter-spacing', 'line-height', 'flex', 'stroke-width',
])
flag('N', ['line-height', 'flex'])
flag('Z', ['z-index', 'opacity', 'stroke-width', 'stroke-dasharray'])
flag('L', ['stroke-dasharray'])
flag('S', ['font-family', 'font-weight', 'font', 'box-shadow'])
flag('LC', ['outline', ...edges.map((e) => 'border' + e)])
flag('C', [
  'color', 'background', 'background-color', 'background-image', 'fill', 'stroke', 'caret-color', 'accent-color',
  'text-decoration-color', 'text-decoration', 'text-emphasis-color', 'outline-color', 'column-rule', 'column-rule-color', 'scrollbar-color',
  'box-shadow', 'text-shadow', 'filter', '-webkit-text-fill-color', 'stop-color', 'flood-color', 'lighting-color',
  ...edges.map((e) => 'border' + e + '-color'),
])
flag('M', ['transition', 'animation', ...['transition', 'animation'].flatMap((p) => ['duration', 'delay', 'timing-function'].map((s) => p + '-' + s))])

const always = new Set(['0', 'auto', 'none', 'inherit', 'initial', 'unset', 'currentcolor', 'transparent', 'inset'])
const lengthUnits = new Set('px rem em ex ch lh rlh cap ic vh vw vmin vmax vb vi svh svw lvh lvw dvh dvw dvmin dvmax cqw cqh cqi cqb cqmin cqmax pt pc cm mm in q'.split(' '))
const easings = new Set(['ease', 'ease-in', 'ease-out', 'ease-in-out', 'linear', 'step-start', 'step-end'])
const easingFunctions = new Set(['cubic-bezier', 'steps', 'linear'])
const colorFunctions = new Set(['rgb', 'rgba', 'hsl', 'hsla', 'hwb', 'lab', 'lch', 'oklab', 'oklch', 'color', 'color-mix'])
const mathFunctions = new Set(['calc', 'min', 'max', 'clamp'])
const opaqueFunctions = new Set(['var', 'env', 'url', 'image-set', 'attr', 'counter', 'counters'])
const namedColors = new Set(('aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen').split(' '))
const unitless = new Set(['z-index', 'opacity', 'font-weight', 'line-height', 'flex'])

function* leaves(text, math = false) {
  for (const part of postcss.list.comma(text)) {
    for (const term of postcss.list.space(part)) {
      const open = term.indexOf('(')
      if (open <= 0 || !term.endsWith(')')) {
        yield* term.startsWith('"') || term.startsWith("'") ? [{ text: term }] : term.split('/').filter(Boolean).map((text) => ({ text, math }))
        continue
      }
      const name = term.slice(0, open).toLowerCase()
      const args = term.slice(open + 1, -1)
      if (name === 'var') yield* leaves(args.slice(args.indexOf(',') + 1 || args.length), math)
      else if (opaqueFunctions.has(name)) continue
      else if (colorFunctions.has(name)) yield { text: term, color: true }
      else if (easingFunctions.has(name)) yield { text: term, easing: true }
      else yield* leaves(args, math || mathFunctions.has(name))
    }
  }
}
function literal(leaf, kinds) {
  const { text, math, color, easing } = leaf
  const word = text.toLowerCase()
  if (color) return text
  if (easing) return kinds.includes('M') ? text : null
  const number = /^([+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?)([a-z%]*)$/.exec(word)
  if (number) {
    const [, digits, unit] = number
    const value = Number(digits)
    if (value === 0 || unit === '%' || unit === 'fr') return null
    if (unit === '') {
      if (math) return null
      return kinds.includes('Z') || kinds.includes('S') || (kinds.includes('N') && value !== 1) ? text : null
    }
    if (kinds.includes('L') && lengthUnits.has(unit)) return text
    if (kinds.includes('M') && (unit === 'ms' || unit === 's')) return text
    return kinds.includes('S') ? text : null
  }
  if (math && /^[+\-*]$/.test(word)) return null
  if (always.has(word)) return null
  if (kinds.includes('S')) return text
  if (/^#[0-9a-f]{3,8}$/.test(word) || (kinds.includes('C') && namedColors.has(word))) return text
  if (kinds.includes('M') && easings.has(word)) return text
  return null
}
function literals(prop, value) {
  const kinds = flags.get(prop) ?? ''
  return [...leaves(value)].map((leaf) => literal(leaf, kinds)).filter(Boolean)
}

function exemption(lines, first, last) {
  for (let line = first - 1; line <= last; line++) {
    const text = lines[line - 1] ?? ''
    const at = text.indexOf(mark)
    if (at < 0) continue
    if (line < first && !['/*', '//', '<!--', '{/*'].some((open) => text.trimStart().startsWith(open))) continue
    let reason = text.slice(at + mark.length).trim()
    for (const close of ['*/}', '*/', '-->']) if (reason.endsWith(close)) reason = reason.slice(0, -close.length).trim()
    return reason
  }
}
function report(file, line, last, what) {
  const where = file.path + ':' + line + ': ' + what
  const reason = exemption(file.lines, line, last)
  if (reason === undefined) file.problems.push(where)
  else if (reason === '') file.problems.push(where + ' (token-check: allow needs a reason)')
  else file.exemptions.push(where + ' (' + reason + ')')
}

function remValue(text) {
  const [, digits, unit] = /^([\d.]+)(px|rem|em)$/.exec(text.toLowerCase()) ?? []
  return unit === undefined ? undefined : Number(digits) / (unit === 'px' ? 16 : 1)
}
function mediaWidths(params) {
  const widths = []
  let from = -1
  let depth = 0
  for (let i = 0; i < params.length; i++) {
    if (params[i] === '(' && depth++ === 0) from = i
    if (params[i] === ')' && --depth === 0) {
      const feature = params.slice(from + 1, i)
      if (/width|height|inline-size|block-size/.test(feature) && !feature.includes('(')) {
        widths.push(...feature.split(/[\s:<>=]+/).filter((word) => remValue(word) !== undefined))
      }
    }
  }
  return widths
}

function css(file, source, firstLine, breakpoints) {
  const root = postcss.parse(source, { from: file.path })
  root.walkDecls((decl) => {
    if (decl.prop.startsWith('--') || decl.parent.name === 'font-face') return
    const found = literals(decl.prop.toLowerCase(), decl.value)
    if (found.length) report(file, firstLine + decl.source.start.line - 1, firstLine + decl.source.end.line - 1, decl.prop + ': ' + decl.value + ' has the literal ' + found.join(', '))
  })
  root.walkAtRules('media', (rule) => {
    for (const width of mediaWidths(rule.params)) {
      if (!breakpoints.includes(remValue(width))) {
        report(file, firstLine + rule.source.start.line - 1, firstLine + rule.source.start.line - 1, '@media ' + rule.params + ' uses ' + width + ', which is not a breakpoint')
      }
    }
  })
}

function styleProps(item, program) {
  const module = item.file.path.endsWith('.mjs')
  const sourceFile = program.getSourceFile(item.path)
  // In a module, a template's substitutions are data like any number, so templates don't count.
  const text = (node, templates = true) => {
    switch (node.kind) {
      case SyntaxKind.StringLiteral:
      case SyntaxKind.NoSubstitutionTemplateLiteral:
        return [node.text]
      case SyntaxKind.NumericLiteral:
        return [Number(node.text)]
      case SyntaxKind.PrefixUnaryExpression:
        return node.operator === SyntaxKind.MinusToken ? text(node.operand).map((value) => -value) : []
      case SyntaxKind.ParenthesizedExpression:
        return text(node.expression, templates)
      case SyntaxKind.ConditionalExpression:
        return [...text(node.whenTrue, templates), ...text(node.whenFalse, templates)]
      case SyntaxKind.TemplateExpression:
        if (!templates) return []
        // Fill each substitution with 1 so a unit after it still shows.
        return [node.head.text + node.templateSpans.map((span) => '1' + span.literal.text).join('')]
      default:
        return []
    }
  }
  const line = (n) => item.firstLine + sourceFile.text.slice(0, n).split('\n').length - 1
  const check = (prop, value, from, to) => {
    const css = typeof value === 'number' ? value + (unitless.has(prop) ? '' : 'px') : value
    const found = literals(prop, css)
    if (found.length) report(item.file, line(from), line(to), prop + ': ' + css + ' has the literal ' + found.join(', '))
  }
  const kebab = (name) => name.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase())
  const strings = (node) => text(node, false).filter((value) => typeof value === 'string')
  const visit = (node) => {
    if (module && node.kind === SyntaxKind.PropertyAssignment && node.name.text && flags.has(kebab(node.name.text))) {
      for (const value of strings(node.initializer)) check(kebab(node.name.text), value, node.name.end, node.end)
    }
    if (module && node.kind === SyntaxKind.BinaryExpression && node.operatorToken.kind === SyntaxKind.EqualsToken &&
      node.left.kind === SyntaxKind.PropertyAccessExpression && node.left.expression.kind === SyntaxKind.PropertyAccessExpression &&
      node.left.expression.name.text === 'style') {
      for (const value of strings(node.right)) check(kebab(node.left.name.text), value, node.left.end, node.end)
    }
    if (node.kind === SyntaxKind.JsxAttribute && node.name.text === 'style' && node.initializer?.expression?.kind === SyntaxKind.ObjectLiteralExpression) {
      for (const property of node.initializer.expression.properties) {
        if (property.kind !== SyntaxKind.PropertyAssignment || !property.name.text) continue
        for (const value of text(property.initializer)) check(kebab(property.name.text), value, property.name.end, property.end)
      }
    }
    visitEachChild(node, (child) => (visit(child), child), undefined)
  }
  visit(sourceFile)
}

// Find the end of a balanced {...} that starts at `start`, skipping string literals.
function closingBrace(text, start) {
  let depth = 0
  for (let i = start; i < text.length; i++) {
    const c = text[i]
    if ("'\"`".includes(c)) for (i++; i < text.length && text[i] !== c; i++) if (text[i] === '\\') i++
    if (c === '{') depth++
    if (c === '}' && --depth === 0) return i
  }
  return -1
}
function markup(file, source, breakpoints, jsx) {
  let fence = ''
  let fenced
  let fenceLine = 0
  const plain = source.split('\n').map((line, index) => {
    const rest = line.trimStart()
    if (fence) {
      if (rest.startsWith(fence)) {
        if (/^css\b/i.test(fenced.info)) css(file, fenced.body.join('\n'), fenceLine, breakpoints)
        fence = ''
      } else fenced.body.push(line)
      return ''.padEnd(line.length)
    }
    const ticks = rest.startsWith('```') ? '```' : rest.startsWith('~~~') ? '~~~' : ''
    if (ticks) {
      fence = ticks
      fenced = { info: rest.slice(3).trim(), body: [] }
      fenceLine = index + 2
      return ''.padEnd(line.length)
    }
    let code = false
    return [...line].map((c) => (c === '`' ? ((code = !code), ' ') : code ? ' ' : c)).join('')
  }).join('\n')
  const lineAt = (offset) => plain.slice(0, offset).split('\n').length
  for (let at = plain.indexOf('style='); at >= 0; at = plain.indexOf('style=', at + 1)) {
    if (at > 0 && !/\s/.test(plain[at - 1])) continue
    const start = at + 'style='.length
    const quote = plain[start]
    if (quote === '"' || quote === "'") {
      const end = plain.indexOf(quote, start + 1)
      if (end < 0) continue
      try {
        css(file, 'a{' + plain.slice(start + 1, end) + '}', lineAt(start), breakpoints)
      } catch (error) {
        file.problems.push(file.path + ':' + lineAt(start) + ': cannot parse style attribute: ' + error.message)
      }
    } else if (quote === '{') {
      const end = closingBrace(source, start)
      if (end > 0) jsx.push({ file, path: file.path + '#' + start, source: 'export default <div style=' + source.slice(start, end + 1) + ' />', firstLine: lineAt(start) })
    }
  }
}

// An Astro component: frontmatter and scripts are code, style blocks are CSS, the rest is markup.
function astro(file, source, breakpoints, jsx) {
  const blank = (text) => text.replace(/[^\n]/g, ' ')
  let rest = source.replace(/^---\n[\s\S]*?\n---(?=\n)/, blank)
  rest = rest.replace(/<!--[\s\S]*?-->/g, blank)
  rest = rest.replace(/<script\b[\s\S]*?<\/script>/g, blank)
  rest = rest.replace(/(<style\b[^>]*>)([\s\S]*?)(<\/style>)/g, (all, open, body, close, at) => {
    const firstLine = rest.slice(0, at + open.length).split('\n').length
    try {
      css(file, body, firstLine, breakpoints)
    } catch (error) {
      file.problems.push(file.path + ':' + firstLine + ': cannot parse style block: ' + error.message)
    }
    return blank(all)
  })
  markup(file, rest, breakpoints, jsx)
}

function scan(files, breakpoints) {
  const results = new Map()
  const jsx = []
  for (const [path, source] of files) {
    const file = { path, lines: source.split('\n'), problems: [], exemptions: [] }
    results.set(path, file)
    if (path.startsWith('design/agent-use/')) {
      const line = file.lines.findIndex((line) => line.includes(mark))
      if (line !== -1) {
        file.problems.push(`${path}:${line + 1}: token-check exemptions are not allowed in agent answers`)
        continue
      }
    }
    if (allowedPaths.some((allowed) => path.startsWith(allowed)) || allowedSuffixes.some((suffix) => path.endsWith(suffix))) continue
    if (path.endsWith('.css')) css(file, source, 1, breakpoints)
    else if (path.endsWith('.tsx') || path.endsWith('.mjs')) jsx.push({ file, path, source, firstLine: 1 })
    else if (path.endsWith('.astro')) astro(file, source, breakpoints, jsx)
    else if (/\.(mdx?|html)$/.test(path)) markup(file, source, breakpoints, jsx)
  }
  if (jsx.length) {
    // The TypeScript API reads files from a project, so stage the sources in a scratch one.
    const dir = mkdtempSync(join(tmpdir(), 'raw-values-'))
    const api = new API({ cwd: dir })
    try {
      jsx.forEach((item, index) => {
        item.name = join(dir, index + (item.path.endsWith('.mjs') ? '.mjs' : '.tsx'))
        writeFileSync(item.name, item.source)
      })
      writeFileSync(join(dir, 'tsconfig.json'), JSON.stringify({ compilerOptions: { jsx: 'preserve', allowJs: true, noLib: true, types: [] }, files: jsx.map((item) => item.name) }))
      const program = api.updateSnapshot({ openProject: join(dir, 'tsconfig.json') }).getProjects()[0].program
      for (const item of jsx) styleProps({ ...item, path: item.name }, program)
    } finally {
      api.close()
      rmSync(dir, { recursive: true, force: true })
    }
  }
  return results
}

function walk(dir, files) {
  for (const path of readdirSync(dir, { recursive: true })) {
    if (/\.(css|tsx|mjs|astro|mdx?|html|svg)$/.test(path) && !path.includes('node_modules')) files.push(['design/' + dir + '/' + path, readFileSync(dir + '/' + path, 'utf8')])
  }
}

// The generated tokens carry the breakpoints, since a media query cannot read a custom property.
const { light } = JSON.parse(readFileSync('packages/tokens/values.json', 'utf8'))
const breakpoints = Object.keys(light).filter((name) => name.startsWith('layout.breakpoint.')).map((name) => remValue(light[name]))
assert(breakpoints.length > 0, 'packages/tokens/values.json has no layout.breakpoint.* tokens')

const files = []
const dirs = process.argv.slice(2)
for (const dir of dirs.length ? dirs : ['docs', 'packages', 'storybook']) walk(dir, files)
assert(files.length > 0, 'no file was scanned')
assert(dirs.length || files.some(([path]) => path.endsWith('.astro')), 'no .astro file was scanned; check the site_files glob')
const results = scan(files, breakpoints)
const problems = [...results.values()].flatMap((file) => file.problems)
const exemptions = [...results.values()].flatMap((file) => file.exemptions)
for (const line of exemptions) console.log('exempt ' + line)
console.log(files.length + ' files, ' + exemptions.length + ' exemptions')
assert.deepEqual(problems, [], 'literal values need a token:\n' + problems.join('\n'))

const fixtures = cases(breakpoints)
const fixtureResults = scan(fixtures.map(({ path, source }) => [path, source]), breakpoints)
for (const { path, fail, exemptions: count = 0 } of fixtures) {
  const { problems, exemptions } = fixtureResults.get(path)
  if (fail) assert(problems.some((problem) => problem.includes(fail)), path + ': expected a problem containing "' + fail + '", got ' + JSON.stringify(problems))
  else assert.deepEqual(problems, [], path + ': expected a pass')
  assert.equal(exemptions.length, count, path + ': exemptions')
}
console.log(fixtures.length + ' fixtures')
