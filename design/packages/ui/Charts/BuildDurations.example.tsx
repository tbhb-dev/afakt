// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A histogram finds the long tail: touching bins of equal width, counts on
// each bin, and a finding that states which edge includes ties.
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink } from './Charts'

// Count of builds per 5-minute duration bin; each bin includes its lower edge.
const bins: { from: number; to: number; builds: number }[] = [
  { from: 0, to: 5, builds: 14 },
  { from: 5, to: 10, builds: 22 },
  { from: 10, to: 15, builds: 9 },
  { from: 15, to: 20, builds: 3 },
  { from: 20, to: 25, builds: 0 },
  { from: 25, to: 30, builds: 2 },
]

export default function BuildDurations() {
  return (
    <div className="designed">
      <Chart
        title="Build duration · last 24 hours"
        finding="The most common duration was 5 to under 10 minutes, with 22 of 50 builds. Two took 25 minutes or longer."
      >
        <Plot
          options={() => ({
            height: 200,
            marginTop: 28,
            marginBottom: 40,
            x: { domain: [0, 30], ticks: [0, 5, 10, 15, 20, 25, 30], label: 'Duration (minutes)', labelAnchor: 'center', labelArrow: 'none', labelOffset: 34 },
            y: { domain: [0, 25], label: 'Builds', labelArrow: 'none', grid: true },
            marks: [
              P.rectY(bins, { x1: 'from', x2: 'to', y: 'builds', fill: ink, stroke: 'var(--afakt-color-surface-level-1)' }),
              P.text(bins, { x: (d) => (d.from + d.to) / 2, y: 'builds', text: (d) => String(d.builds), dy: -8 }),
            ],
          })}
        />
        <Values
          caption="Builds by duration · each bin includes its lower edge"
          headers={['Duration', 'Builds']}
          rows={bins.map((d) => [`${d.from} to under ${d.to} min`, d.builds])}
        />
      </Chart>
    </div>
  )
}
