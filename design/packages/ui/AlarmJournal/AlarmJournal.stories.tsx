import React from 'react'
import { AlarmJournal } from './AlarmJournal'

export default { tags: ['experimental'], title: 'Components/Alarm journal', component: AlarmJournal }

export const Recovery = () => (
  <AlarmJournal events={[
    { id: 'rx-7-3', time: '2026-05-02T12:05:00Z', actor: 'Monitor', tag: 'RX-7', priority: 1, transition: 'Returned to normal', reason: 'Receiver reachable' },
    { id: 'rx-7-2', time: '2026-05-02T12:02:00Z', actor: 'Mira', tag: 'RX-7', priority: 1, transition: 'Acknowledged', reason: 'Switching to standby' },
    { id: 'rx-7-1', time: '2026-05-02T12:00:00Z', actor: 'Monitor', tag: 'RX-7', priority: 1, transition: 'Active', reason: 'Receiver offline' },
  ]} />
)
