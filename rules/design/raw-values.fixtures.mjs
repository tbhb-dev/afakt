// Sources for raw-values.test.mjs to scan with raw-values.mjs. `fail` is text the problem must contain; without it the
// source must pass. `exemptions` is how many exemptions the source reports.
const t = 'var(--afakt-space-8)'

// One literal per category, written as a CSS declaration, a TSX style prop and an MDX style attribute.
const categories = {
  color: ['background: #123456', "background: '#123456'", 'background: #123456'],
  'color function': ['color: rgb(1 2 3)', "color: 'oklch(0.5 0.1 200)'", 'color: color-mix(in srgb, red 20%, blue)'],
  'named color': ['color: rebeccapurple', "color: 'tomato'", 'color: tomato'],
  type: ['font-size: 14px', "fontSize: '14px'", 'font-size: 14px'],
  'font family': ['font-family: Georgia, serif', "fontFamily: 'Georgia'", 'font-family: Georgia'],
  'font weight': ['font-weight: 600', 'fontWeight: 600', 'font-weight: 600'],
  space: ['padding: 8px', 'padding: 8', 'padding: 8px'],
  size: ['max-width: 22rem', "minHeight: '60vh'", 'width: 42ch'],
  shape: ['border-radius: 4px', "borderRadius: '4px'", 'border-radius: 4px'],
  stroke: ['border: 1px solid var(--afakt-line)', "outline: '2px solid red'", 'outline-offset: 2px'],
  motion: ['transition: opacity 200ms ease-out', "transition: 'opacity 200ms'", 'transition-duration: 0.2s'],
  easing: ['animation: spin var(--afakt-motion-entry) linear', "transitionTimingFunction: 'ease-in'", 'transition-timing-function: cubic-bezier(0, 0, 1, 1)'],
  depth: ['z-index: 3', 'zIndex: 3', 'z-index: 3'],
  shadow: ['box-shadow: 0 1px 2px black', "boxShadow: '0 1px 2px black'", 'box-shadow: 0 1px 2px #000'],
  opacity: ['opacity: 0.5', 'opacity: 0.5', 'opacity: 0.5'],
  'logical border': ['border-block-end: 1px solid red', "borderInlineStart: '1px solid red'", 'border-inline-end: 2px solid black'],
  'text shadow': ['text-shadow: 0 0 2px #000', "textShadow: '0 0 2px #000'", 'text-shadow: 0 0 2px #000'],
  filter: ['filter: drop-shadow(0 0 2px rgb(0 0 0))', "filter: 'drop-shadow(0 0 2px rgb(0 0 0))'", 'filter: drop-shadow(0 0 2px rgb(0 0 0))'],
  'flex basis': ['flex: 1 1 20ch', "flex: '1 1 20ch'", 'flex: 2'],
}
const failing = Object.entries(categories).flatMap(([name, [stylesheet, prop, attribute]]) => [
  { path: `design/packages/ui/Fixture/${name}.css`, source: `.a {\n  ${stylesheet};\n}\n`, fail: 'literal' },
  { path: `design/packages/ui/Fixture/${name}.tsx`, source: `export const A = () => <div style={{ ${prop} }} />\n`, fail: 'literal' },
  { path: `design/docs/${name}.mdx`, source: `# Page\n\n<div style="${attribute}">text</div>\n`, fail: 'literal' },
])

// Each value and shorthand that stays allowed.
const allowed = [
  'padding: 0', 'width: auto', 'box-shadow: none', 'color: inherit', 'color: initial', 'color: unset', 'color: currentColor',
  'background: transparent', 'width: 100%', 'grid-template-columns: 1fr 2fr', 'flex: 1', 'line-height: 1',
  `padding: calc(${t} * 2)`, `margin: calc(${t} + var(--afakt-space-4))`, 'width: min(var(--afakt-width-pane), 100%)',
  'border: none', 'border: var(--afakt-border-width-rule) solid var(--afakt-line)', 'transition: opacity var(--afakt-motion-entry) var(--afakt-motion-easing)',
  'z-index: var(--afakt-z-index-popover)', 'font: var(--afakt-text-body-medium)', `padding: var(--local, ${t})`, 'font-weight: inherit',
].map((declaration, index) => ({ path: `design/packages/ui/Fixture/allowed-${index}.css`, source: `.a {\n  ${declaration};\n}\n` }))

const exempt = '/* token-check: allow brand mark from the logo file */'
export const cases = (breakpoints) => [
  ...failing,
  ...allowed,
  { path: 'design/packages/ui/Fixture/media-bad.css', source: '@media (max-width: 41.5rem) {\n  .a { display: none }\n}\n', fail: 'not a breakpoint' },
  { path: 'design/packages/ui/Fixture/media-range.css', source: '@media (width >= 41.5rem) {\n  .a { display: none }\n}\n', fail: 'not a breakpoint' },
  { path: 'design/packages/ui/Fixture/media-ok.css', source: `@media (max-width: ${breakpoints[0]}rem) and (pointer: coarse) {\n  .a { display: none }\n}\n` },
  { path: 'design/packages/ui/Fixture/media-px.css', source: `@media (min-width: ${breakpoints[0] * 16}px) {\n  .a { display: none }\n}\n` },
  { path: 'design/packages/ui/Fixture/media-other.css', source: '@media (prefers-reduced-motion: reduce), (forced-colors: active) {\n  .a { display: none }\n}\n' },
  { path: 'design/packages/ui/Fixture/fenced.mdx', source: '# Page\n\n```css\n.a {\n  color: #fff;\n}\n```\n', fail: 'literal' },
  { path: 'design/packages/ui/Fixture/jsx-style.mdx', source: '# Page\n\n<div style={{ padding: 12 }}>text</div>\n', fail: 'literal' },
  { path: 'design/packages/ui/Fixture/html-style.html', source: '<p\n  style="margin: 8px"></p>\n', fail: 'literal' },
  // Pages that show a raw value as text are not styles.
  { path: 'design/docs/shown.mdx', source: '# Page\n\n| Width | Use |\n| --- | --- |\n| 16px | Gutter `style="margin: 8px"` |\n\n```ts\nconst c = { color: "#fff" }\n```\n\n```css\n.a { color: var(--afakt-text); }\n```\n' },
  { path: 'design/packages/ui/Fixture/plain-object.tsx', source: "export const c = { color: '#fff', padding: 8 }\nexport const A = () => <div style={{ padding: 'var(--afakt-space-8)', width: size, maxWidth: wide ? undefined : '50%' }} />\n" },
  { path: 'design/packages/ui/Fixture/custom-property.css', source: '@font-face {\n  font-family: Chivo;\n}\n.a {\n  --cut: 5px;\n}\n' },
  { path: 'design/packages/starlight-site/theme.css', source: '.a { color: #fff; padding: 8px }\n', fail: 'literal' },
  // Astro components: style blocks and style attributes; frontmatter and scripts are code.
  { path: 'design/packages/starlight-site/Block.astro', source: '---\nconst size = "8px"\n---\n<p>text</p>\n<style>\n  p { color: #123456; }\n</style>\n', fail: 'Block.astro:6: color: #123456' },
  { path: 'design/packages/starlight-site/Attribute.astro', source: '<p style="margin: 8px">text</p>\n', fail: 'literal' },
  { path: 'design/packages/starlight-site/Comment.astro', source: '<!-- an old <script> lived here -->\n<p>text</p>\n<style>\n  p { color: #123456; }\n</style>\n<script>\n  const n = 1\n</script>\n', fail: 'Comment.astro:4: color: #123456' },
  { path: 'design/packages/starlight-site/Broken.astro', source: '<style>\n  p { color: var(--afakt-text)\n</style>\n', fail: 'cannot parse style block' },
  { path: 'design/packages/starlight-site/global.astro', source: '<style is:global>\n  p { margin: 8px; }\n</style>\n', fail: 'margin: 8px' },
  // biome-ignore lint/suspicious/noTemplateCurlyInString: the fixture is source that holds a template
  { path: 'design/packages/starlight-site/template.mjs', source: 'export const size = (el, w) => { el.style.width = `${w}px` }\n' },
  { path: 'design/packages/starlight-site/Code.astro', source: '---\nconst c = { color: "#fff" }\n---\n<p style={{ padding: "var(--afakt-space-8)" }}>text</p>\n<script>\n  document.body.style.color = "#fff"\n</script>\n<style>\n  p { color: var(--afakt-text); }\n</style>\n' },
  // Modules: string values of CSS-named properties and element.style assignments; numbers are data.
  { path: 'design/packages/starlight-site/overrides.mjs', source: 'export default { styleOverrides: { borderColor: "#abcdef" } }\n', fail: 'border-color: #abcdef' },
  { path: 'design/packages/starlight-site/client.mjs', source: 'export function f(el) {\n  el.style.padding = "8px"\n}\n', fail: 'client.mjs:2: padding: 8px' },
  { path: 'design/packages/starlight-site/data.mjs', source: 'export const layout = { width: 640, height: 480, padding: 8 }\nexport const theme = { borderColor: "var(--afakt-line)" }\nexport function f(el, w) {\n  el.style.width = w + "px"\n}\n' },
  // Allowed paths.
  { path: 'design/packages/tokens/tokens.json', source: '{ "afakt": { "canvas": { "$value": { "hex": "#111113" } } } }' },
  { path: 'design/packages/tokens/generate.mjs', source: 'const x = 1\n' },
  { path: 'vendor/palette/palette.css', source: '.a { color: #fff; padding: 8px }\n' },
  { path: 'design/docs/architecture/diagram.svg', source: '<svg style="fill: #fff"></svg>\n' },
  // Exemptions.
  { path: 'design/packages/ui/Fixture/exempt-same-line.css', source: `.a {\n  color: #fff; ${exempt}\n}\n`, exemptions: 1 },
  { path: 'design/packages/ui/Fixture/exempt-above.css', source: `.a {\n  ${exempt}\n  color: #fff;\n}\n`, exemptions: 1 },
  { path: 'design/packages/ui/Fixture/exempt-tsx.tsx', source: `export const A = () => (\n  <div\n    style={{\n      // token-check: allow matches the printed page\n      width: 640,\n    }}\n  />\n)\n`, exemptions: 1 },
  { path: 'design/docs/exempt.mdx', source: '# Page\n\n<!-- token-check: allow matches the printed page -->\n<div style="width: 640px"></div>\n', exemptions: 1 },
  { path: 'design/packages/ui/Fixture/exempt-media.css', source: '/* token-check: allow print layout */\n@media (max-width: 41.5rem) {\n  .a { display: none }\n}\n', exemptions: 1 },
  { path: 'design/packages/ui/Fixture/exempt-no-reason.css', source: '.a {\n  color: #fff; /* token-check: allow */\n}\n', fail: 'needs a reason' },
  { path: 'design/packages/ui/Fixture/exempt-no-reason.tsx', source: 'export const A = () => (\n  <div\n    style={{\n      // token-check: allow\n      width: 640,\n    }}\n  />\n)\n', fail: 'needs a reason' },
  { path: 'design/packages/ui/Fixture/exempt-other-line.css', source: '.a {\n  margin: 0; /* token-check: allow wrong declaration */\n  color: #fff;\n}\n', fail: 'literal' },
]
