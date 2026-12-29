import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { FixturesIssues as issues } from '@afakt/fixtures'
import React from 'react'
import { expect, within } from 'storybook/test'
import { StateChip } from './StateChip'

export default {
  tags: ['experimental'],
  title: 'Components/State chip',
  component: StateChip,
  parameters: {
    layout: 'fullscreen',
    docs: {
      story: { inline: false, height: 340 },
      description: { component: 'A read-only status has no tab stop.' },
    },
  },
}
export const Default = () => (
  <div className="row">
    {(
      ['Routine', 'Watch', 'Decision', 'Unknown', 'Ended'] as const
    ).map((state) => (
      <StateChip key={state} state={state} />
    ))}
  </div>
)
Default.parameters = { layout: 'centered' }
Default.play = ({ canvasElement }: { canvasElement: HTMLElement }) => {
  expect(within(canvasElement).getByText('Unknown')).toBeInTheDocument()
}
export const InGrid = {
  tags: ['test-case'],
  parameters: { layout: 'centered' },
  render: () => (
    <div style={{ display: 'grid', width: 'var(--afakt-layout-width-lane)' }}>
      {(['Routine', 'Watch', 'Decision', 'Unknown', 'Ended'] as const).map((state) => (
        <StateChip key={state} state={state} />
      ))}
    </div>
  ),
  play: ({ canvasElement }: { canvasElement: HTMLElement }) => {
    const spaces = Array.from(canvasElement.querySelectorAll('.chip'), (chip) => {
      const box = chip.getBoundingClientRect()
      expect(box.width).toBeLessThan(chip.parentElement!.getBoundingClientRect().width)
      const content = document.createRange()
      content.selectNodeContents(chip)
      // The border is the colored edge, where a chip has one.
      const space = box.right - parseFloat(getComputedStyle(chip).borderRightWidth) - content.getBoundingClientRect().right
      expect(space).toBeGreaterThan(0)
      return Math.round(space)
    })
    expect(new Set(spaces).size).toBe(1)
  },
}
export const Blocked = () => (
  <StateChip state="Watch">
    {issues[1].id} · {issues[1].readiness}
  </StateChip>
)

Blocked.parameters = { layout: 'centered' }

function status(state: React.ComponentProps<typeof StateChip>['state'], cause: React.ReactNode) {
  return (
    <Example page="Releases and versions">
      <StateChip state={state}><span>{cause}</span></StateChip>
    </Example>
  )
}
export const Routine = () => status('Routine', 'Release planned')
export const Watch = () => status('Watch', 'Standby capacity low')
export const Decision = () => status('Decision', 'Approve one retry')
export const Unknown = () => status('Unknown', 'Unknown · No sample')
export const Ended = () => status('Ended', 'Deployment complete')
export const Parent = () => status('Watch', <>
  {release} · Blocked by SG-179 · <span className="muted">Affected</span>{' '}
  <span className="figure">1</span> <span className="muted">of</span>{' '}
  <span className="figure">4</span> · Oldest wait 52 min · Sam Park · Due <Time iso={sample.due} />
</>)
