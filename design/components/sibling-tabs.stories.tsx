import { interaction } from '../_lib/interaction'
import { release } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example, activate } from './story-examples'
import React from 'react'
import { Time } from '../_lib/time'
import { sample } from '../_lib/fixtures/times'
import { SiblingTabs } from './sibling-tabs'

export default { title: 'Components/Sibling tabs', component: SiblingTabs }
export const Default = () => (
  <div className="designed">
    <SiblingTabs
      label="Build SG-176"
      items={{
        Overview: 'Review pending',
        'Attempts and verification results': 'Attempt 2 · 41 checks passed',
        History: <>Opened at <Time iso={sample.opened} /></>,
      }}
    />
  </div>
)

const Build = () => (
  <Example>
    <SiblingTabs
      label="Build SG-176"
      items={{ Overview: 'Review pending', History: <>Opened at <Time iso={sample.opened} /></> }}
    />
  </Example>
)
export const Active = { render: Build, play: activate('.tabs span:nth-child(2) button') }
export const Disabled = () => (
  <Example>
    <SiblingTabs label="Release" disabled="History" items={{ Overview: 'History is offline.', History: null }} />
  </Example>
)
export const LongText = () => (
  <Example>
    <SiblingTabs label="Related issues" items={{ [release]: 'Waiting for review', History: 'Review requested' }} />
  </Example>
)
export const Empty = () => (
  <Example>
    <SiblingTabs label="Build" items={{ Attempts: 'No attempts yet.', Evidence: 'No checks recorded.' }} />
  </Example>
)

export const Hover = {
  render: Build,
  play: interaction('.tabs button', 'hover'),
}

export const Focus = {
  render: Build,
  play: interaction('.tabs button', 'focus'),
}
