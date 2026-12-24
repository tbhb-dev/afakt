// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Somebody has to act on each alarm. Nobody has to act on a summary entry, so it has no badge.
import { AlarmList } from './AlarmList'
import { Timeline } from '../Timeline/Timeline'

export default function AlarmsAndSummary() {
  return (
    <div className="designed">
      <h2>Alarms</h2>
      <AlarmList readAt="2026-12-21T07:30:00Z" alarms={[
        {
          number: 'A-18', title: 'A worker’s disk is full', level: 'today', state: 'open',
          consequence: 'New builds wait for the other two workers.',
          responders: ['agent'], agent_until: '2026-12-21T09:20:00Z',
          tried: ['The worker deleted its unused images, which freed 3 GB'],
          raised_at: '2026-12-21T07:20:00Z',
        },
        {
          number: 'A-17', title: 'The signing key expires tonight', level: 'today', state: 'open',
          consequence: 'From midnight on, no release can ship.',
          responders: ['operator'],
          tried: ['An agent prepared a new key', 'It asked for the approval that only you can give'],
          raised_at: '2026-12-21T06:05:00Z',
        },
      ]} />
      <h2>Summary</h2>
      <Timeline events={[
        { id: 'summary-2', actor: 'Agent', action: 'Freed disk space', time: '2026-12-21T04:10:00Z', change: 'Deleted 12 old images on worker-b' },
        { id: 'summary-1', actor: 'Fault manager', action: 'Reconnected a workload', time: '2026-12-21T01:42:00Z', change: 'The connection was gone for 40 seconds' },
      ]} />
    </div>
  )
}
