import { interaction } from '@afakt/fixtures'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { Example, activate } from '@afakt/fixtures'
import React from 'react'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { AlarmBadge } from './AlarmBadge'

export default { tags: ['experimental'], title: 'Components/Alarm badge', component: AlarmBadge }
const ruleDetails = 'Ada Chen · Scheduled host maintenance'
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
      'Out of service',
    ].map((mode, index) => (
      <AlarmBadge
        key={index}
        priority={3}
        count="1 host"
        cause="Check standby capacity"
        mode={mode}
        ruleDetails={ruleDetails}
        shelved={index === 0}
      />
    ))}
  </div>
)

function badge(priority: 1 | 2 | 3, mode?: React.ReactNode, shelved = false) {
  return (
    <Example page="Active alarms">
      <AlarmBadge priority={priority} count="2 hosts" cause="Restore standby capacity" mode={mode} ruleDetails={ruleDetails} shelved={shelved} />
    </Example>
  )
}
export const Acknowledged = () => (
  <AlarmBadge priority={1} count="1 host" cause="Restore registry access" acknowledged />
)
export const Returned = () => (
  <AlarmBadge priority={2} count="1 host" cause="Registry reachable" active={false} />
)
export const High = () => badge(1)
export const Medium = () => badge(2)
export const Low = () => badge(3)
export const Shelved = () => badge(3, <>Ⅱ Shelved until <Time iso={sample.due} /></>, true)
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
    <AlarmBadge priority={3} count="0 hosts" cause="Standby capacity restored" ruleDetails={ruleDetails} handling="Out of service" />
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
