// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A sparkline sits beside each changing measure and states its direction in
// words. A gap in the samples stays a gap; it never reads as a flat line.
import { Sparkline } from './Sparkline'

const reported = '2026-12-19T14:00:00Z'

export default function QueueDepthSparklines() {
  return (
    <div className="designed">
      <Sparkline
        label="Build queue depth"
        unit="issues"
        target={10}
        reported={reported}
        values={[4, 5, 7, 8, 11, 12]}
      />
      <Sparkline
        label="Review queue depth"
        unit="issues"
        target={10}
        reported={reported}
        values={[9, 8, null, 6, 5, 5]}
      />
    </div>
  )
}
