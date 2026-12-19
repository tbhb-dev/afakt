import React from 'react'
import { Timeline } from './Timeline'

export default { tags: ['experimental'], title: 'Components/Timeline', component: Timeline }

export const Activity = () => (
  <Timeline events={[
    { id: 'revision-4', actor: 'Mira (human)', action: 'Changed milestone', time: '2026-05-02T12:00:00Z', change: 'From May to June' },
    { id: 'revision-3', actor: 'Scheduler (service)', action: 'Assigned owner', time: '2026-05-01T12:00:00Z', change: 'From unassigned to Mira' },
  ]} />
)
