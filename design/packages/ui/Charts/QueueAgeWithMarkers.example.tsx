// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Markers sit on their own row over the trace so the trace stays visible.
// The alarm spans onset to confirmed recovery and carries its priority
// symbol and word; once recovered it takes the handled outline. A deploy is
// a neutral tick. The event table gives each time and links each record.
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink, neutral } from './Charts'

const at = (hm: string) => new Date(`2026-12-19T${hm}:00Z`)

const samples = [
  ['13:00', 22], ['13:10', 24], ['13:20', 41], ['13:30', 63],
  ['13:40', 68], ['13:50', 47], ['14:00', 31],
].map(([t, minutes]) => ({ at: at(t as string), minutes: minutes as number }))

const alarm = { onset: at('13:27'), recovered: at('13:53'), label: '◆ P2 Medium · recovered 13:53' }
const deploy = { at: at('13:15'), label: 'Deploy r58 · 13:15' }

export default function QueueAgeWithMarkers() {
  return (
    <div className="designed">
      <Chart
        title="Build queue · oldest item age"
        finding="Queue age passed 60 minutes at 13:27 UTC, 12 minutes after deploy r58, and recovery was confirmed at 13:53 UTC. The timing alone doesn't show that the deploy caused it."
      >
        <Plot
          options={() => ({
            height: 240,
            marginTop: 56,
            marginBottom: 40,
            marginRight: 88,
            x: { type: 'utc', label: 'Time (UTC)', ticks: 4, tickFormat: '%H:%M', labelAnchor: 'center', labelArrow: 'none', labelOffset: 34 },
            y: { domain: [0, 80], ticks: [0, 20, 40, 60, 80], label: 'Minutes', labelArrow: 'none', grid: true },
            marks: [
              P.ruleY([60], { stroke: neutral, strokeDasharray: '6 4' }),
              P.text([60], { y: (d) => d, frameAnchor: 'right', text: () => 'Limit 60 min', dx: 84, textAnchor: 'end', dy: -8 }),
              P.line(samples, { x: 'at', y: 'minutes', stroke: ink, strokeWidth: 2 }),
              P.rect([alarm], { x1: 'onset', x2: 'recovered', y1: 84, y2: 92, fill: 'none', stroke: 'var(--afakt-color-alarm-handled-border)', clip: false }),
              P.text([alarm], { x: 'onset', y: 92, text: 'label', dy: -10, textAnchor: 'start', clip: false }),
              P.ruleX([deploy], { x: 'at', y1: 0, y2: 80, stroke: neutral }),
              P.text([deploy], { x: 'at', y: 80, text: 'label', dx: -4, dy: 6, textAnchor: 'end', lineAnchor: 'top' }),
            ],
          })}
        />
        <Values
          caption="Events · times in UTC"
          headers={['Event', 'Start', 'End', 'Record']}
          rows={[
            ['Deploy r58', '13:15', '—', <a href="https://deploys.example/r58">Deploy r58</a>],
            ['◆ P2 Medium · queue age over 60 min', '13:27', '13:53', <a href="https://alarms.example/queue-age/1427">Alarm record</a>],
          ]}
        />
      </Chart>
    </div>
  )
}
