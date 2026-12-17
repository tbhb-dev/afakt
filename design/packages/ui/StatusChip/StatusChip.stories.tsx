import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example } from '@afakt/fixtures'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { FixturesIssues as issues } from '@afakt/fixtures'
import React from 'react'
import { StatusChip } from './StatusChip'

export default {
  title: 'Components/Status chip',
  component: StatusChip,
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
      ['Routine', 'Watch', 'Decision', 'Alarm', 'Unknown', 'Ended'] as const
    ).map((state) => (
      <StatusChip key={state} state={state} />
    ))}
  </div>
)
Default.parameters = { layout: 'centered' }
export const Blocked = () => (
  <StatusChip state="Alarm">
    {issues[1].id} · {issues[1].readiness}
  </StatusChip>
)

Blocked.parameters = { layout: 'centered' }

function status(state: React.ComponentProps<typeof StatusChip>['state'], cause: React.ReactNode) {
  return (
    <Example page="Releases and versions">
      <StatusChip state={state}><span>{cause}</span></StatusChip>
    </Example>
  )
}
export const Routine = () => status('Routine', 'Release planned')
export const Watch = () => status('Watch', 'Standby capacity low')
export const Decision = () => status('Decision', 'Approve one retry')
export const Alarm = () => status('Alarm', 'P1 High · Restore registry access')
export const Acknowledged = () => status('Alarm', <>P1 High · Acknowledged at <Time iso={sample.acknowledged} /></>)
export const Shelved = () => status('Alarm', <>P1 High · Shelved until <Time iso={sample.due} /></>)
export const Disabled = () => status('Unknown', 'Disabled · Evaluation stopped')
export const Unknown = () => status('Unknown', 'Unknown · No sample')
export const Ended = () => status('Ended', 'Deployment complete')
export const Parent = () => status('Watch', <>
  {release} · Blocked by SG-179 · <span className="muted">Affected</span>{' '}
  <span className="figure">1</span> <span className="muted">of</span>{' '}
  <span className="figure">4</span> · Oldest wait 52 min · Sam Park · Due <Time iso={sample.due} />
</>)
