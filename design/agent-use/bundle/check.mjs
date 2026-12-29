// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The page of one button holds the base styles and the button's, and none of
// the engines that other components bring.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import test from 'node:test'
import { gzipSync } from 'node:zlib'

const modules = JSON.parse(readFileSync('dist/modules.json', 'utf8'))
const assets = (suffix) => readdirSync('dist/assets').filter((file) => file.endsWith(suffix)).map((file) => readFileSync(`dist/assets/${file}`))
const gzip = (suffix) => assets(suffix).reduce((sum, file) => sum + gzipSync(file, { level: 9 }).length, 0)

test('the page has the base styles and the button, with its styles', () => {
  for (const file of ['Base/Base.css', 'Disabled/Disabled.css', 'Designed/Designed.css', 'Controls/Controls.css', 'Button/Button.tsx', 'Button/Button.css']) {
    assert.ok(modules.some((id) => id.endsWith(`/node_modules/@afakt/ui/${file}`)), `the bundle lacks ${file}`)
  }
  assert.ok(assets('.css').length, 'the build wrote no style sheet')
})

test('the page holds no code of the heavy engines', () => {
  const engines = /\/node_modules\/(diff2html|shiki|@shikijs\/[^/]+|@observablehq\/plot)\//
  const found = new Set(modules.map((id) => id.match(engines)?.[1]).filter(Boolean))
  assert.deepEqual([...found], [])
})

test('size', (t) => {
  t.diagnostic(`JavaScript ${gzip('.js')} bytes, CSS ${gzip('.css')} bytes, both gzip`)
})
