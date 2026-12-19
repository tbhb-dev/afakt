// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A timeline answers "What else was happening while this build waited?"
// Each build gets its own row with time across the top. Work is a solid span
// and a wait is a labeled outline. The running build ends at the observation
// time.
import * as P from '@observablehq/plot'
import { Chart, Plot, ink, neutral } from './Charts'

type Span = { row: string; kind: 'Work' | 'Wait'; from: Date; to: Date; label: string }

const at = (hm: string) => new Date(`2026-12-19T${hm}:00Z`)
const observed = at('14:00')

const spans: Span[] = [
  { row: 'Build r57', kind: 'Work', from: at('13:02'), to: at('13:34'), label: 'Passed' },
  { row: 'Build r58', kind: 'Wait', from: at('13:10'), to: at('13:34'), label: 'Wait 24 min' },
  { row: 'Build r58', kind: 'Work', from: at('13:34'), to: observed, label: 'Running · 26 min' },
]

export default function RunnerSlotTimeline() {
  return (
    <div className="designed">
      <Chart
        title="Runner slot 1 · builds"
        finding="Build r58 waited 24 minutes while build r57 held the only slot. It started at 13:34 UTC and has run for 26 minutes as of 14:00 UTC."
      >
        <Plot
          options={() => ({
            height: 170,
            marginLeft: 96,
            marginRight: 150,
            marginTop: 48,
            x: { type: 'utc', axis: 'top', domain: [at('13:00'), observed], ticks: 4, tickFormat: '%H:%M', label: 'Time (UTC)', labelAnchor: 'center', labelArrow: 'none' },
            y: { domain: ['Build r57', 'Build r58'], label: null },
            marks: [
              P.barX(spans.filter((s) => s.kind === 'Wait'), { y: 'row', x1: 'from', x2: 'to', fill: 'none', stroke: neutral, strokeDasharray: '4 3', insetTop: 8, insetBottom: 8 }),
              P.barX(spans.filter((s) => s.kind === 'Work'), { y: 'row', x1: 'from', x2: 'to', fill: ink, insetTop: 8, insetBottom: 8 }),
              P.ruleX([observed], { stroke: neutral }),
              P.text(spans.filter((s) => s.kind === 'Wait'), { y: 'row', x: 'from', text: 'label', dy: -24, textAnchor: 'start' }),
              P.text(spans.filter((s) => s.kind === 'Work'), { y: 'row', x: 'to', text: 'label', dx: 6, textAnchor: 'start' }),
            ],
          })}
        />
      </Chart>
    </div>
  )
}
