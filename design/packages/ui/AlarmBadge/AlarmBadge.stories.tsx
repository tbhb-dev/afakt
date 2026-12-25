import React from 'react'
import { SbC24ComponentGapsRelease as release } from '@afakt/fixtures'
import { AlarmBadge, type AlarmLevel } from './AlarmBadge'

export default { tags: ['experimental'], title: 'Components/Alarm badge', component: AlarmBadge }

const states = ['open', 'acknowledged', 'shelved', 'ended', 'closed'] as const
const allStates = (level: AlarmLevel) => (
  <div className="designed">
    {states.map(state => (
      <div className="row" key={state}><AlarmBadge level={level} state={state} /> Restore standby capacity · 2 hosts</div>
    ))}
  </div>
)
export const Now = () => allStates('now')
export const Today = () => allStates('today')
export const LongText = () => (
  <div className="designed">
    <div><AlarmBadge level="today" state="acknowledged" /> {release} · 12 hosts</div>
  </div>
)
