// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each event names its actor, action, time and change, newest first.
import { Timeline } from './Timeline'

export default function ReviewHistory() {
  return (
    <div className="designed">
      <Timeline events={[
        { id: '3', actor: 'merge queue', action: 'Merged PR 304', time: '2026-12-19T22:15:00Z', change: 'main moved to the merged commit' },
        { id: '2', actor: 'review run', action: 'Approved PR 304', time: '2026-12-19T22:13:00Z', change: 'Review state changed to approved' },
        { id: '1', actor: 'afakt-design', action: 'Opened PR 304', time: '2026-12-19T21:55:00Z', change: 'Six pattern pages proposed' },
      ]} />
    </div>
  )
}
