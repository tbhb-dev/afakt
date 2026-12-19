// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The summary sorts by priority, then puts the longest-active alarm first.
import { AlarmSummary } from './AlarmSummary'

export default function AlarmsByPriority() {
  return (
    <div className="designed">
      <AlarmSummary alarms={[
        { tag: 'build-queue', priority: 2, description: 'Queue age over 45 min', action: 'Add a runner', type: 'High limit', activeSeconds: 1260, active: true, acknowledged: true },
        { tag: 'merge-queue', priority: 1, description: 'Main is red', action: 'Revert the last merge', type: 'Failed check', activeSeconds: 420, active: true, acknowledged: false },
        { tag: 'docs-deploy', priority: 3, description: 'Deploy slower than usual', action: 'Review at standup', type: 'Low rate', activeSeconds: 2700, active: true, acknowledged: false },
        { tag: 'review-runs', priority: 2, description: 'Reviews waiting 30 min', action: 'Start a reviewer', type: 'High limit', activeSeconds: 300, active: false, acknowledged: false },
      ]} />
    </div>
  )
}
