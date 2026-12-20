// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A fixed-height list that scrolls on its own and takes keyboard focus.
import { ScrollArea } from './ScrollArea'

const runs = Array.from({ length: 12 }, (_, i) => `Run ${40 + i} · queued ${i + 1} min ago`)

export default function QueuedRuns() {
  return (
    <div className="designed">
      <ScrollArea aria-label="Queued runs">
        <ul>{runs.map(run => <li key={run}>{run}</li>)}</ul>
      </ScrollArea>
    </div>
  )
}
