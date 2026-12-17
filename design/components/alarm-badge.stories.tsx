import { interaction } from '../_lib/interaction'
import { release } from '../_lib/fixtures/sb-c24-component-gaps'
import { Example, activate } from './story-examples'
import React from 'react'
import { Time } from '../_lib/time'
import { sample } from '../_lib/fixtures/times'
import { AlarmBadge } from './alarm-badge'

export default { title: 'Components/Alarm badge', component: AlarmBadge }
export const Default = () => (
  <div className="designed">
    <AlarmBadge
      priority={1}
      count="2 hosts"
      cause="Drain before disk exhaustion"
    />
    <AlarmBadge priority={2} count="4 hosts" cause="Reassign stalled builds" />
    {[
      <>Ⅱ Shelved until <Time iso={sample.due} /></>,
      'Suppressed by design during drain',
      '⊘ Disabled · Out of service',
    ].map((mode, index) => (
      <AlarmBadge
        key={index}
        priority={3}
        count="1 host"
        cause="Check standby capacity"
        mode={mode}
      />
    ))}
  </div>
)

function badge(priority: 1 | 2 | 3, mode?: React.ReactNode) {
  return (
    <Example page="Active alarms">
      <AlarmBadge priority={priority} count="2 hosts" cause="Restore standby capacity" mode={mode} />
    </Example>
  )
}
export const High = () => badge(1)
export const Medium = () => badge(2)
export const Low = () => badge(3)
export const Shelved = () => badge(3, <>Ⅱ Shelved until <Time iso={sample.due} /></>)
export const SuppressedByDesign = () => badge(3, 'Suppressed by design during drain')
export const OutOfService = () => badge(3, 'Out of service')
export const Disabled = () => badge(3, '⊘ Disabled')
export const Details = { render: () => <Shelved />, play: activate('.alarm summary') }
export const LongText = () => (
  <Example page="Active alarms">
    <AlarmBadge priority={2} count="12 hosts" cause={release} />
  </Example>
)
export const Empty = () => (
  <Example page="Active alarms">
    <AlarmBadge priority={3} count="0 hosts" cause="Standby capacity restored" mode="Out of service" />
  </Example>
)

export const Hover = {
  render: () => <Shelved />,
  play: interaction('.alarm summary', 'hover'),
}

export const Focus = {
  render: () => <Shelved />,
  play: interaction('.alarm summary', 'focus'),
}
