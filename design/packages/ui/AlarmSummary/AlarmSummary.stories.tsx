import React from 'react'
import { AlarmSummary } from './AlarmSummary'

export default { tags: ['experimental'], title: 'Patterns/Alarm summary', component: AlarmSummary }

export const AlarmList = () => (
  <AlarmSummary alarms={[
    { tag: 'RX-7', priority: 1, description: 'Receiver offline', action: 'Switch to standby', type: 'Communication', activeSeconds: 240, active: true, acknowledged: false },
    { tag: 'Q-4', priority: 2, description: 'Queue rising', action: 'Check capacity', type: 'High limit', activeSeconds: 480, active: true, acknowledged: true },
    { tag: 'RP-1', priority: 3, description: 'Slow replay', action: 'Review recovery', type: 'Low rate', activeSeconds: 120, active: false, acknowledged: false },
  ]} />
)
