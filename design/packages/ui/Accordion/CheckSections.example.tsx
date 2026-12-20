// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each heading opens its own section; type="multiple" lets several stay open.
import { Accordion as R } from 'radix-ui'
import { Accordion } from './Accordion'

const checks = [
  ['unit', 'Unit tests', '412 passed in 3 min'],
  ['lint', 'Lint', 'No findings'],
  ['feed', 'Release feed', 'Timed out after 2s on attempt 1'],
]

export default function CheckSections() {
  return (
    <div className="designed">
      <Accordion type="multiple" defaultValue={['feed']}>
        {checks.map(([value, title, detail]) => (
          <R.Item key={value} value={value}>
            <R.Header>
              <span className="reticle"><R.Trigger className="rx-item">{title}</R.Trigger></span>
            </R.Header>
            <R.Content>{detail}</R.Content>
          </R.Item>
        ))}
      </Accordion>
    </div>
  )
}
