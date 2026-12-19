// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A full trend labels both ends of a linear scale that starts at zero, names
// the unit once on the axis and draws the limit as a labeled reference line.
import * as P from '@observablehq/plot'
import { Chart, Plot, ink, referenceInk } from './Charts'

// Oldest item in the build queue, sampled every 10 minutes.
const samples: { at: Date; minutes: number }[] = [
  ['13:00', 30], ['13:10', 31], ['13:20', 33], ['13:30', 34],
  ['13:40', 36], ['13:50', 39], ['14:00', 42],
].map(([t, minutes]) => ({ at: new Date(`2026-12-19T${t}:00Z`), minutes: minutes as number }))

const limit = 60

export default function QueueAgeTrend() {
  return (
    <div className="designed">
      <Chart
        title="Build queue · oldest item age"
        finding="42 minutes at 14:00 UTC, up 12 minutes in one hour. The limit is 60 minutes. All samples present."
      >
        <Plot
          options={() => ({
            height: 200,
            marginRight: 72,
            marginTop: 28,
            marginBottom: 40,
            x: { type: 'utc', label: 'Time (UTC)', ticks: 4, tickFormat: '%H:%M', labelAnchor: 'center', labelArrow: 'none', labelOffset: 34 },
            y: { domain: [0, limit], ticks: [0, 20, 40, 60], label: 'Minutes', labelArrow: 'none', grid: true },
            marks: [
              P.ruleY([limit], { stroke: referenceInk, strokeDasharray: '6 4' }),
              P.text([limit], { y: (d) => d, frameAnchor: 'right', text: () => 'Limit 60 min', dx: 68, textAnchor: 'end', dy: -8 }),
              P.line(samples, { x: 'at', y: 'minutes', stroke: ink, strokeWidth: 2 }),
              P.dot(samples.slice(-1), { x: 'at', y: 'minutes', fill: ink, r: 4 }),
              P.text(samples.slice(-1), { x: 'at', y: 'minutes', text: (d) => `${d.minutes} min`, dx: 8, textAnchor: 'start' }),
            ],
          })}
        />
      </Chart>
    </div>
  )
}
