// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A chart reads in order: a title naming the measure and scope, a finding
// that states the answer in words, the plot, then a table with the same values.
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink } from './Charts'

const failures: [job: string, count: number][] = [
  ['Unit tests', 9],
  ['Lint', 4],
  ['Docs build', 2],
]

export default function FailedChecksByJob() {
  return (
    <div className="designed">
      <Chart
        title="Failed checks by job · last 7 days"
        finding="Unit tests failed 9 times in the last 7 days, more than lint (4) and the docs build (2) together."
      >
        <Plot
          options={() => ({
            height: 160,
            marginLeft: 88,
            marginRight: 40,
            marginBottom: 40,
            y: { domain: failures.map(([job]) => job), label: null },
            x: { domain: [0, 10], ticks: 5, label: 'Failed checks', labelAnchor: 'center', labelArrow: 'none', labelOffset: 34 },
            marks: [
              P.barX(failures, { y: ([job]) => job, x: ([, n]) => n, fill: ink, insetTop: 6, insetBottom: 6 }),
              P.text(failures, { y: ([job]) => job, x: ([, n]) => n, text: ([, n]) => String(n), dx: 10 }),
            ],
          })}
        />
        <Values
          caption="Failed checks by job · last 7 days"
          headers={['Job', 'Failed checks']}
          rows={failures.map(([job, n]) => [job, n])}
        />
      </Chart>
    </div>
  )
}
