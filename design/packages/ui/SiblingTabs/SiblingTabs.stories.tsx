import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import { expect } from 'storybook/test'
import React from 'react'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { SiblingTabs } from './SiblingTabs'

export default { tags: ['experimental'], title: 'Components/Sibling tabs', component: SiblingTabs }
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
export const Disabled = {
  render: () => (
    <Example>
      <SiblingTabs label="Release" disabled="History" items={{ Overview: 'History is offline.', History: null }} />
    </Example>
  ),
  play: async ({ canvas }) => {
    await expect(canvas.getByRole('tab', { name: 'History' })).toBeDisabled()
  },
}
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
