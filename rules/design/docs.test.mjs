// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import test from 'node:test'

const read = file => readFileSync(file, 'utf8')
const design = process.env.AFAKT_DESIGN_DIR || 'design'
const pages = process.env.AFAKT_DESIGN_PAGES || 'docs/src/content/docs/knowledge/design'
const site = `${pages}/components`

// Follow local barrels. UI uses PascalCase for components and lower case for helpers.
function* components(file) {
  const source = read(file)
  for (const [, path] of source.matchAll(/^export \* from ['"](.+?)['"]/gm)) {
    const base = resolve(dirname(file), path)
    const child = [`${base}.tsx`, `${base}.ts`, `${base}/index.ts`].find(existsSync)
    assert.ok(child, `Cannot resolve ${path} in ${file}`)
    yield* components(child)
  }
  for (const [, list] of source.matchAll(/^export\s*\{([^}]+)\}/gm)) {
    for (const item of list.split(',')) {
      const name = item.trim().split(/\s+as\s+/).at(-1)
      if (/^[A-Z]/.test(name)) yield name
    }
  }
  for (const [, name] of source.matchAll(/^export (?:function|const|class) ([A-Z]\w*)/gm)) yield name
}

test('each UI component has a props table', () => {
  const documented = new Set()
  // Component pages keep their props tables on the Code tab.
  for (const file of readdirSync(site, { recursive: true })) {
    if (!file.endsWith('.mdx')) continue
    for (const [, name] of read(`${site}/${file}`).matchAll(/^<PropsTable source=\{\w+\} of="(\w+)" \/>/gm)) documented.add(name)
  }
  const exported = new Set(components(`${design}/packages/ui/index.ts`))
  assert.ok(exported.size)
  assert.deepEqual(documented, exported)
})

const statuses = ['draft', 'experimental', 'preview', 'stable', 'deprecated']
const listed = ['preview', 'stable']
const metaTags = source => (source.match(/^(?:export default|const meta\b[^=]*=) \{[\s\S]*?\btags: \[([^\]]*)\]/m)?.[1] ?? '')
  .split(',').map(tag => tag.trim().replace(/^'|'$/g, '')).filter(Boolean)

test('each story file has one status, and only preview and stable join the manifest', () => {
  const files = readdirSync(design, { recursive: true }).filter(file => /^(packages|docs)\/.*\.stories\.tsx$/.test(file))
  assert.ok(files.length)
  for (const file of files) {
    const tags = metaTags(read(`${design}/${file}`))
    const status = tags.filter(tag => statuses.includes(tag))
    assert.equal(status.length, 1, `${file} needs one status tag of ${statuses.join(', ')}`)
    assert.equal(tags.includes('manifest'), listed.includes(status[0]), `${file}: manifest goes with ${listed.join(' and ')}`)
    const components = readdirSync(dirname(`${design}/${file}`)).filter(name => /(?<!\.stories|\.example|\.test)\.tsx$/.test(name))
    if (!components.length) assert.equal(status[0], 'draft', `${file} has no component of its own, so it stays draft`)
  }
})

test('a docs-site component page has its component status', () => {
  for (const file of readdirSync(site, { recursive: true }).filter(file => file.endsWith('/index.mdx'))) {
    const folder = `${site}/${dirname(file)}`
    const status = read(`${folder}/index.mdx`).match(/^status: (\S+)$/m)?.[1]
    const components = new Set(readdirSync(folder).filter(page => page.endsWith('.mdx'))
      .flatMap(page => [...read(`${folder}/${page}`).matchAll(/"@afakt\/ui\/([\w-]+)\//g)].map(match => match[1])))
    assert.ok(components.size, `${folder} imports no component`)
    for (const name of components) assert.deepEqual([status], metaTags(read(`${design}/packages/ui/${name}/${name}.stories.tsx`)).filter(tag => statuses.includes(tag)), `${folder} status matches ${name}`)
  }
})

// The tabbed layout of component pages on the docs site.
test('docs-site component pages follow the tabbed layout', () => {
  const order = ['When to use', 'When not to use', 'Anatomy', 'States', 'Content', 'Phone', 'Related']
  const required = ['When to use', 'Anatomy', 'States', 'Phone']
  const h2 = source => [...source.matchAll(/^## (.+)$/gm)].map(match => match[1])
  const sections = source => source.split(/^## /m).slice(1)
  const folders = readdirSync(site, { recursive: true })
    .filter(file => file.endsWith('/index.mdx'))
    .map(file => `${site}/${dirname(file)}`)
  assert.ok(folders.length, 'no component pages on the docs site')
  for (const folder of folders) {
    for (const tab of ['index', 'code', 'accessibility']) assert.ok(existsSync(`${folder}/${tab}.mdx`), `${folder} needs ${tab}.mdx`)

    const guidelines = read(`${folder}/index.mdx`)
    assert.match(guidelines, /^description: \S/m, `${folder}/index.mdx needs a description`)
    assert.match(guidelines.split(/^## /m)[0], /^<Example /m, `${folder}/index.mdx needs an Example before its first heading`)
    const headings = h2(guidelines)
    assert.deepEqual(headings, order.filter(name => headings.includes(name)), `${folder}/index.mdx headings`)
    for (const name of required) assert.ok(headings.includes(name), `${folder}/index.mdx needs ${name}`)

    const code = read(`${folder}/code.mdx`)
    const parts = sections(code)
    assert.equal(parts.at(-1)?.split('\n')[0], 'Props', `${folder}/code.mdx ends with Props`)
    for (const part of parts.slice(0, -1)) assert.match(part, /^<Example /m, `${folder}/code.mdx: ${part.split('\n')[0]} needs an Example`)
    for (const [, name, body] of parts.at(-1).matchAll(/^### (\w+)\n([\s\S]*?)(?=^### |(?![\s\S]))/gm)) {
      assert.match(body, new RegExp(`^<PropsTable source=\\{\\w+\\} of="${name}" />`, 'm'), `${folder}/code.mdx: ${name} needs its PropsTable`)
    }

    assert.ok(h2(read(`${folder}/accessibility.mdx`)).includes('Keyboard and speech'), `${folder}/accessibility.mdx needs Keyboard and speech`)
  }
})

// Pattern pages on the docs site keep the Storybook headings, with Examples optional.
test('docs-site pattern pages follow the pattern layout', () => {
  const folder = `${pages}/patterns`
  const files = readdirSync(folder).filter(file => file.endsWith('.mdx') && file !== 'index.mdx')
  assert.ok(files.length, 'no pattern pages on the docs site')
  for (const file of files) {
    const source = read(`${folder}/${file}`)
    const headings = [...source.matchAll(/^## (.+)$/gm)].map(match => match[1])
    const layout = ['Problem', 'Rules', 'Examples', 'Components used'].filter(name => name !== 'Examples' || headings.includes(name))
    assert.deepEqual(headings, layout, file)
    const examples = source.match(/^<Example /gm)?.length ?? 0
    assert.equal(examples, headings.includes('Examples') ? 1 : 0, `${file} has one lead Example, under Examples`)
    if (examples) assert.match(source.split('## Examples\n')[1].split('\n## ')[0], /^<Example /m, file)
  }
})

test('the alarm pattern links to the architecture for levels, states, and shelving', () => {
  const source = read(`${pages}/patterns/alarms.mdx`)
  for (const target of ['#levels', '#the-life-of-an-alarm', 'delivery/#shelving']) {
    assert.ok(source.includes(`](/knowledge/engineering/architecture/alarms/${target})`), target)
  }
})

// A low alarm rate and a low-water mark are ordinary words.
const oldAlarmWords = /\bP[123] (high|medium|low)\b|[▲◆●] P[123]\b|\[P[123]\]|\balarm[-.]?(high|medium|low)\b(?![- ]water\b)|\b(high|medium|low)[- ](priority alarm|alarm(?![- ](rate|volume|load)s?\b))|\balarm priorit|suppressed by design|alarm flood/i
const oldAlarmLines = (file, source) => source.split('\n')
  .flatMap((line, index) => oldAlarmWords.test(line) ? [`${file}:${index + 1}: ${line.trim()}`] : [])

test('alarms have levels, not priorities', () => {
  assert.deepEqual(oldAlarmLines('page.mdx', 'Now\n  P1 High\nToday'), ['page.mdx:2: P1 High'])
  for (const old of ['alarm-high', 'color.alarm.low.fg', 'AlarmLow', 'a low alarm', 'High alarms', 'Low alarm mark', 'high-priority alarm rate', 'alarm priority']) {
    assert.equal(oldAlarmLines('page.mdx', old).length, 1, old)
  }
  for (const ordinary of ['low alarm rate', 'High alarm volume', 'alarm-low-water', 'alarm-high-water']) {
    assert.deepEqual(oldAlarmLines('page.mdx', ordinary), [])
  }
  const found = [`${design}/packages`, `${design}/docs`, `${design}/storybook`, pages].flatMap(folder => {
    const files = readdirSync(folder, { recursive: true }).filter(file => /\.(tsx?|css|json|mjs|mdx)$/.test(file) && !file.includes('node_modules'))
    assert.ok(files.length, folder)
    return files.flatMap(file => oldAlarmLines(`${folder}/${file}`, read(`${folder}/${file}`)))
  })
  assert.ok(!found.length, `old alarm words:\n${found.join('\n')}`)
})

test('standard components have source, stories and a docs-site page', () => {
  const sections = {
    'Actions': ['Link'],
    'Code and logs': ['CodeBlock', 'InlineCode', 'Kbd'],
    'Inputs': ['TextField', 'TextArea', 'NumberInput', 'Combobox', 'Multiselect', 'DateAndTimeRange'],
  }
  const exported = new Set(components(`${design}/packages/ui/index.ts`))
  for (const [section, names] of Object.entries(sections)) {
    for (const name of names) {
      const title = name[0] + name.slice(1).replace(/[A-Z]/g, ' $&').toLowerCase()
      const slug = title.toLowerCase().replaceAll(' ', '-')
      const base = `${design}/packages/ui/${name}/${name}`
      assert.ok(exported.has(name), name)
      assert.ok(read(`${base}.tsx`).includes(`export function ${name}(`), name)
      const stories = read(`${base}.stories.tsx`)
      assert.ok(stories.includes(`title: 'Components/${title}'`), name)
      assert.ok(stories.includes(`component: ${name}`), name)
      const folder = readdirSync(site, { recursive: true }).find(file => file.endsWith(`/${slug}/code.mdx`))
      assert.ok(folder, `${name} needs a docs-site page in ${section}`)
      assert.match(read(`${site}/${folder}`), new RegExp(`^<PropsTable source=\\{\\w+\\} of="${name}" />`, 'm'), name)
    }
  }
})
