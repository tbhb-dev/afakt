// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A refresh can reorder the rows. An open row stays open.
import { useState } from 'react'
import { Button } from '../Button/Button'
import { DisclosureList } from './DisclosureList'

const profile = (id: string, provider: string, name: string) => ({
  id,
  cells: [provider, <strong>{name}</strong>, 'Not loaded yet'],
  details: <p>Secret: <code>{id}</code></p>,
})
const profiles = [
  profile('claude-code-overnight', 'Claude Code', 'overnight'),
  profile('anthropic-api-trials', 'Anthropic API', 'trials'),
]

export default function LlmProfiles() {
  const [items, setItems] = useState(profiles)
  return (
    <div>
      <p><Button onClick={() => setItems((rows) => rows.toReversed())}>Refresh</Button></p>
      <DisclosureList label="LLM profiles" items={items} />
    </div>
  )
}
