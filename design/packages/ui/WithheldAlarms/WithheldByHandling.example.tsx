// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Shelved, suppressed and out-of-service alarms sit in separate groups, outside active totals.
import { WithheldAlarms } from './WithheldAlarms'

const hour = 60 * 60 * 1000
const at = (offset: number) => new Date(Date.now() + offset).toISOString()

export default function WithheldByHandling() {
  return (
    <div className="designed">
      <WithheldAlarms
        onExpire={() => {}}
        alarms={[
          { tag: 'docs-deploy', priority: 3, actor: 'coord', reason: 'Known slow CDN purge', since: at(-hour), handling: 'Shelved', until: at(2 * hour) },
          { tag: 'build-queue', priority: 2, actor: 'Maintenance mode', reason: 'Runner image rollout', since: at(-2 * hour), handling: 'Suppressed by design' },
          { tag: 'windows-runner', priority: 2, actor: 'tbhb', reason: 'Host replaced', since: at(-26 * hour), handling: 'Out of service' },
        ]}
      />
    </div>
  )
}
