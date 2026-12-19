// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A chart reads in order: a title naming the measure and scope, a finding
// that states the answer in words, the plot, then a table with the same values.
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink } from './Charts'

const overdue: [step: string, count: number][] = [
  ['Review', 6],
  ['Fix', 3],
  ['Merge', 1],
]

export default function OverdueByStep() {
  return (
    <div className="designed">
      <Chart
        title="Overdue issues by step"
        finding="Review has 6 overdue issues, Fix has 3 and Merge has 1."
      >
        <Plot
          options={() => ({
            height: 160,
            marginLeft: 64,
            marginRight: 40,
            y: { domain: overdue.map(([step]) => step), label: null },
            marginBottom: 40,
            x: { domain: [0, 6], ticks: 3, label: 'Overdue issues', labelAnchor: 'center', labelArrow: 'none', labelOffset: 34 },
            marks: [
              P.barX(overdue, { y: ([step]) => step, x: ([, n]) => n, fill: ink, insetTop: 6, insetBottom: 6 }),
              P.text(overdue, { y: ([step]) => step, x: ([, n]) => n, text: ([, n]) => String(n), dx: 10 }),
            ],
          })}
        />
        <Values
          caption="Overdue issues by step"
          headers={['Step', 'Overdue issues']}
          rows={overdue.map(([step, n]) => [step, n])}
        />
      </Chart>
    </div>
  )
}
