// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from 'node:assert/strict'
import { cases } from './raw-values.fixtures.mjs'
import { scan } from './raw-values.mjs'

const breakpoints = [48, 64]
const allowedPaths = ['design/packages/tokens/tokens.json', 'design/packages/tokens/generate.mjs', 'vendor/palette/']
const fixtures = cases(breakpoints)
const results = scan(fixtures.map(({ path, source }) => [path, source]), breakpoints, { allowedPaths })
for (const { path, fail, exemptions: count = 0 } of fixtures) {
  const { problems, exemptions } = results.get(path)
  if (fail) assert(problems.some((problem) => problem.includes(fail)), `${path}: expected a problem containing "${fail}", got ${JSON.stringify(problems)}`)
  else assert.deepEqual(problems, [], `${path}: expected a pass`)
  assert.equal(exemptions.length, count, `${path}: exemptions`)
}

const exempted = [['answer.css', '.a {\n  color: #fff; /* token-check: allow brand */\n}\n']]
const [answer] = scan(exempted, breakpoints, { agentAnswers: true }).values()
assert.deepEqual(answer.problems, ['answer.css:2: token-check exemptions are not allowed in agent answers'])
assert.deepEqual(answer.exemptions, [])
console.log(`${fixtures.length} fixtures`)
