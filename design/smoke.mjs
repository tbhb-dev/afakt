import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'

// Start without generated files and check them at the Storybook CLI boundary.
const cwd = mkdtempSync(join(tmpdir(), 'storybook-'))
try {
  for (const file of [
    'package.json',
    'packages/tokens/editor-package.json',
    'packages/tokens/editor.mjs',
    'packages/tokens/generate.mjs',
    'packages/tokens/scopes.json',
    'packages/tokens/tokens.json',
    'packages/tokens/workbench.json',
    'packages/ui/line-overview/layout.mjs',
    'packages/ui/line-overview/routes.ts',
    'node_modules/@radix-ui/colors/package.json',
    'node_modules/@radix-ui/colors/index.js',
    'node_modules/elkjs/lib/elk.bundled.js',
  ]) {
    mkdirSync(join(cwd, dirname(file)), { recursive: true })
    copyFileSync(file, join(cwd, file))
  }
  mkdirSync(join(cwd, 'node_modules/.bin'))
  writeFileSync(join(cwd, 'node_modules/.bin/storybook'), `#!/bin/sh
test -s packages/tokens/tokens.css && test -s packages/tokens/values.mjs && test -s packages/tokens/extension/light.json && test -s packages/tokens/extension/dark.json && test -s packages/ui/line-overview/layout.json
`, { mode: 0o755 })
  execFileSync(process.execPath, ['--run', 'storybook'], { cwd, stdio: 'inherit' })
} finally {
  rmSync(cwd, { recursive: true, force: true })
}

for (const page of ['index.html', 'iframe.html']) {
  assert.match(readFileSync('storybook-static/' + page, 'utf8'), /<script/)
}
const { entries } = JSON.parse(readFileSync('storybook-static/index.json', 'utf8'))
for (const section of ['Foundation', 'Components', 'Patterns', 'Data visualization', 'Content']) {
  assert(Object.values(entries).some(entry => entry.title.startsWith(section + '/')), section)
}
for (const id of [
  'foundation-surfaces--docs',
  'components-overview--docs',
  'components-app-shell--expanded',
  'components-linked-records--docs',
  'components-linked-records--default',
  'components-record-view--card',
  'components-status-tile--status-wall-tile',
  'components-countdown--release',
  'components-timeline--activity',
  'components-conversation--live-reply',
  'patterns-readiness-checks--docs',
  'patterns-alarm-summary--alarm-list',
  'patterns-go-or-no-go-poll--go-no-go-poll',
  'patterns-overview--docs',
  'patterns-alarms--latched',
]) {
  assert(entries[id], id)
}
