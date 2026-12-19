// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Two traces name themselves at their ends, so no key is needed. A dashed
// stroke tells them apart without relying on color.
import * as P from '@observablehq/plot'
import { Chart, Plot, ink, neutral } from './Charts'

type Sample = { queue: 'Build' | 'Review'; at: Date; minutes: number }

const times = ['13:00', '13:15', '13:30', '13:45', '14:00']
const ages: Record<Sample['queue'], number[]> = {
  Build: [30, 33, 35, 38, 42],
  Review: [18, 16, 17, 15, 14],
}
const samples: Sample[] = (Object.keys(ages) as Sample['queue'][]).flatMap((queue) =>
  ages[queue].map((minutes, i) => ({ queue, at: new Date(`2026-12-19T${times[i]}:00Z`), minutes })),
)
const last = samples.filter((s) => s.at.getTime() === Date.parse('2026-12-19T14:00:00Z'))

export default function QueueAgeEndLabels() {
  return (
    <div className="designed">
      <Chart
        title="Oldest item age by queue"
        finding="At 14:00 UTC the build queue reached 42 minutes and rising. The review queue fell to 14 minutes."
      >
        <Plot
          options={() => ({
            height: 200,
            marginRight: 120,
            marginTop: 28,
            marginBottom: 40,
            x: { type: 'utc', label: 'Time (UTC)', ticks: 4, tickFormat: '%H:%M', labelAnchor: 'center', labelArrow: 'none', labelOffset: 34 },
            y: { domain: [0, 60], ticks: [0, 20, 40, 60], label: 'Minutes', labelArrow: 'none', grid: true },
            marks: [
              P.line(samples.filter((s) => s.queue === 'Build'), { x: 'at', y: 'minutes', stroke: ink, strokeWidth: 2 }),
              P.line(samples.filter((s) => s.queue === 'Review'), { x: 'at', y: 'minutes', stroke: neutral, strokeDasharray: '6 4', strokeWidth: 2 }),
              P.text(last, { x: 'at', y: 'minutes', text: (d: Sample) => `${d.queue} ${d.minutes} min`, dx: 8, textAnchor: 'start' }),
            ],
          })}
        />
      </Chart>
    </div>
  )
}
