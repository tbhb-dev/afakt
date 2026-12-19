// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A timeline puts concurrent attempts on separate rows with time across the
// top. Work is a solid span, a wait is a labeled outline, and the retry gap
// between them stays visible. The open attempt ends at the observation time.
import * as P from '@observablehq/plot'
import { Chart, Plot, ink, neutral } from './Charts'

type Span = { row: string; kind: 'Work' | 'Wait'; from: Date; to: Date; label: string }

const at = (hm: string) => new Date(`2026-12-19T${hm}:00Z`)
const observed = at('14:00')

const spans: Span[] = [
  { row: 'Attempt 1', kind: 'Wait', from: at('13:00'), to: at('13:12'), label: 'Wait 12 min' },
  { row: 'Attempt 1', kind: 'Work', from: at('13:12'), to: at('13:31'), label: 'Failed' },
  { row: 'Attempt 2', kind: 'Wait', from: at('13:38'), to: at('13:44'), label: 'Wait 6 min' },
  { row: 'Attempt 2', kind: 'Work', from: at('13:44'), to: observed, label: 'Running · 16 min' },
]

export default function BuildAttemptsTimeline() {
  return (
    <div className="designed">
      <Chart
        title="Build r58 · attempts"
        finding="Attempt 1 failed at 13:31 UTC. Attempt 2 waited 6 minutes for a slot and has run for 16 minutes as of 14:00 UTC."
      >
        <Plot
          options={() => ({
            height: 170,
            marginLeft: 96,
            marginRight: 150,
            marginTop: 48,
            x: { type: 'utc', axis: 'top', domain: [at('13:00'), observed], ticks: 4, tickFormat: '%H:%M', label: 'Time (UTC)', labelAnchor: 'center', labelArrow: 'none' },
            y: { domain: ['Attempt 1', 'Attempt 2'], label: null },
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
