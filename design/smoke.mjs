import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

for (const page of ['index.html', 'iframe.html']) {
  assert.match(readFileSync('storybook-static/' + page, 'utf8'), /<script/)
}
const { entries } = JSON.parse(readFileSync('storybook-static/index.json', 'utf8'))
for (const section of ['Foundation', 'Components', 'Patterns', 'Data visualization', 'Platforms', 'Content']) {
  assert(Object.values(entries).some(entry => entry.title.startsWith(section + '/')), section)
}
for (const id of ['components-components--docs', 'patterns-patterns--docs', 'patterns-alarms--latched', 'platforms-web-views-issue-card--states']) {
  assert(entries[id], id)
}
