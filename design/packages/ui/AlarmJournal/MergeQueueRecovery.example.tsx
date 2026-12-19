// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Onset, acknowledgement, return and reset stay separate events, each with its actor and reason.
import { AlarmJournal } from './AlarmJournal'

export default function MergeQueueRecovery() {
  return (
    <div className="designed">
      <AlarmJournal events={[
        { id: '1', time: '2026-12-19T14:02:00Z', actor: 'merge-queue monitor', tag: 'merge-queue', priority: 1, transition: 'Raised', reason: 'Main failed the unit tests' },
        { id: '2', time: '2026-12-19T14:05:00Z', actor: 'coord', tag: 'merge-queue', priority: 1, transition: 'Acknowledged', reason: 'Reverting the last merge' },
        { id: '3', time: '2026-12-19T14:21:00Z', actor: 'merge-queue monitor', tag: 'merge-queue', priority: 1, transition: 'Returned to normal', reason: 'Main passed after the revert' },
        { id: '4', time: '2026-12-19T14:23:00Z', actor: 'coord', tag: 'merge-queue', priority: 1, transition: 'Reset', reason: 'Latched alarm cleared after review' },
      ]} />
    </div>
  )
}
