// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from 'node:assert/strict'
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import test from 'node:test'

const read = file => readFileSync(file, 'utf8')
const site = '../docs/src/content/docs/contributing/design/components'
const pages = section => readdirSync(`docs/${section}`)
  .filter(file => file.endsWith('.mdx') && file !== 'README.mdx')
  .map(file => `docs/${section}/${file}`)

// Follow local barrels. UI uses PascalCase for components and lower case for helpers.
function* components(file) {
  const source = read(file)
  for (const [, path] of source.matchAll(/^export \* from ['"](.+?)['"]/gm)) {
    const base = resolve(dirname(file), path)
    const child = [base + '.tsx', base + '.ts', base + '/index.ts'].find(existsSync)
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
  for (const file of pages('components')) {
    const source = read(file)
    assert.match(source, /^import \* as UI from '@afakt\/ui'/m, file)
    const props = source.split('## Props\n')[1]?.split('\n## ')[0] ?? ''
    const tables = [...props.matchAll(/^<ArgTypes of=\{UI\.(\w+)\} \/>/gm)]
    assert.ok(tables.length, `${file} needs ArgTypes under Props`)
    for (const [, name] of tables) documented.add(name)
  }
  // Pages moved to the docs site keep their props tables on the Code tab.
  for (const file of readdirSync(site, { recursive: true })) {
    if (!file.endsWith('.mdx')) continue
    for (const [, name] of read(`${site}/${file}`).matchAll(/^<PropsTable source=\{\w+\} of="(\w+)" \/>/gm)) documented.add(name)
  }
  const exported = new Set(components('packages/ui/index.ts'))
  assert.ok(exported.size)
  assert.deepEqual(documented, exported)
})

test('component and pattern sections follow their layouts', () => {
  const layouts = {
    components: ['Purpose', 'Example', 'When to use', 'Anatomy', 'States', 'Props', 'Keyboard and speech', 'Phone'],
    patterns: ['Problem', 'Rules', 'Examples', 'Components used'],
  }
  for (const [section, layout] of Object.entries(layouts)) {
    for (const file of pages(section)) {
      const source = read(file)
      const headings = [...source.matchAll(/^## (.+)$/gm)].map(match => match[1])
      assert.deepEqual(headings, layout, file)
      const examples = source.split(`## ${section === 'components' ? 'Example' : 'Examples'}\n`)[1].split('\n## ')[0]
      assert.match(examples, /^<Canvas /m, file)
    }
  }
})

const statuses = ['draft', 'experimental', 'preview', 'stable', 'deprecated']
const listed = ['preview', 'stable']
const metaTags = source => (source.match(/^(?:export default|const meta\b[^=]*=) \{[\s\S]*?\btags: \[([^\]]*)\]/m)?.[1] ?? '')
  .split(',').map(tag => tag.trim().replace(/^'|'$/g, '')).filter(Boolean)

test('each story file has one status, and only preview and stable join the manifest', () => {
  const files = readdirSync('.', { recursive: true }).filter(file => /^(packages|docs)\/.*\.stories\.tsx$/.test(file))
  assert.ok(files.length)
  for (const file of files) {
    const tags = metaTags(read(file))
    const status = tags.filter(tag => statuses.includes(tag))
    assert.equal(status.length, 1, `${file} needs one status tag of ${statuses.join(', ')}`)
    assert.equal(tags.includes('manifest'), listed.includes(status[0]), `${file}: manifest goes with ${listed.join(' and ')}`)
    const components = readdirSync(dirname(file)).filter(name => /(?<!\.stories|\.example|\.test)\.tsx$/.test(name))
    if (!components.length) assert.equal(status[0], 'draft', `${file} has no component of its own, so it stays draft`)
  }
})

test('a docs-site component page has its component status', () => {
  for (const file of readdirSync(site, { recursive: true }).filter(file => file.endsWith('/index.mdx'))) {
    const folder = `${site}/${dirname(file)}`
    const status = read(`${folder}/index.mdx`).match(/^status: (\S+)$/m)?.[1]
    const components = new Set(readdirSync(folder).filter(page => page.endsWith('.mdx'))
      .flatMap(page => [...read(`${folder}/${page}`).matchAll(/"@afakt\/ui\/(\w+)\//g)].map(match => match[1])))
    assert.ok(components.size, `${folder} imports no component`)
    for (const name of components) assert.deepEqual([status], metaTags(read(`packages/ui/${name}/${name}.stories.tsx`)).filter(tag => statuses.includes(tag)), `${folder} status matches ${name}`)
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
  const folder = '../docs/src/content/docs/contributing/design/patterns'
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

test('standard components have source, stories and a page in their section', () => {
  const sections = {
    'Actions': ['Link'],
    'Code and logs': ['CodeBlock', 'InlineCode', 'Kbd'],
    'Inputs': ['TextField', 'TextArea', 'NumberInput', 'Combobox', 'Multiselect', 'DateAndTimeRange'],
  }
  const index = read('docs/components/README.mdx')
  const exported = new Set(components('packages/ui/index.ts'))
  for (const [section, names] of Object.entries(sections)) {
    const entries = index.split(`## ${section}\n`)[1].split('\n## ')[0]
    for (const name of names) {
      const title = name[0] + name.slice(1).replace(/[A-Z]/g, ' $&').toLowerCase()
      const slug = title.toLowerCase().replaceAll(' ', '-')
      const base = `packages/ui/${name}/${name}`
      assert.ok(exported.has(name), name)
      assert.ok(read(base + '.tsx').includes(`export function ${name}(`), name)
      const stories = read(base + '.stories.tsx')
      assert.ok(stories.includes(`title: 'Components/${title}'`), name)
      assert.ok(stories.includes(`component: ${name}`), name)
      const page = read(`docs/components/${slug}.mdx`)
      assert.ok(page.includes(`from '../../${base}.stories.tsx'`), name)
      assert.ok(page.includes(`<ArgTypes of={UI.${name}} />`), name)
      const linkText = name === 'Link' ? 'Link component' : title
      assert.ok(entries.includes(`[${linkText}](./?path=/docs/components-${slug}--docs)`), name)
    }
  }
})
