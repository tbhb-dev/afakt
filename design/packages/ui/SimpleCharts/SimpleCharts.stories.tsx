import { TimesSample as exampleTimes } from '@afakt/fixtures'
import { SbC01VizLibsOverdue as overdue } from '@afakt/fixtures'
import * as P from '@observablehq/plot'
import React from 'react'
import { Time } from '../Time/Time'
import { TimesSample as sample } from '@afakt/fixtures'
import { Chart, Plot, ink } from '../Charts/Charts'
export default { tags: ['draft'], title: 'Data visualization/Simple charts' }
export const Default = () => (
  <Chart
    title="Overdue issues by step"
    finding={<>Review has 6 overdue issues, Fix has 3 and Merge has 1. All three queues reported at <Time iso={sample.reported} />.</>}
  >
    <Plot options={() => ({
      height: 200, marginLeft: 74, marginRight: 52,
      y: { domain: overdue.map(d => d[0]), label: null },
      x: { label: null, ticks: 4, domain: [0, 6] },
      marks: [
        P.barX(overdue, { y: d => d[0], x: d => d[1], fill: ink, insetTop: 5, insetBottom: 5 }),
        P.text(overdue, { y: d => d[0], x: d => d[1], text: d => d[1], dx: 12 }),
      ],
    })} />
  </Chart>
)

import { Surface } from '@afakt/fixtures'
import { History, at } from '@afakt/fixtures'
import { Values, neutral } from '../Charts/Charts'
import { SbC33DatavizStatesSeries as s, SbC33DatavizStatesBins as bins } from '@afakt/fixtures'
import { Sparkline } from '../Sparkline/Sparkline'
import { RangeIndicator } from '../RangeIndicator/RangeIndicator'
import { CountBadge } from '../CountBadge'
function Capacity({ total }: { total: number }) {
  const used = total ? 18 : 0
  return (
    <Chart
      title="Runner capacity"
      finding={
        <>
          Occupied <CountBadge value={used} /> of <CountBadge value={total} /> usable slots ·{' '}
          {at(60)}
        </>
      }
    >
      {total ? (
        <>
          <meter value={used} max={total} aria-label="Occupied slots" /> 75%
        </>
      ) : (
        <p className="unknown">Unknown share · No usable slots</p>
      )}
    </Chart>
  )
}
export const QueueSparkline = () => (
  <Surface>
    <Sparkline values={s.depth} label="Review queue" unit="items" target={5} reported={exampleTimes.reported} />
    <details open>
      <summary>Inspect full trend</summary>
      <History title="Review queue" data={s.depth} unit="items" interval={60} limit={5} />
    </details>
  </Surface>
)
export const LatencyLine = () => (
  <Surface>
    <History
      title="Merge latency"
      unit="ms"
      source="Merge worker"
      data={s.latency}
      note="One gap precedes the spike."
    />
  </Surface>
)
export const SlotStep = () => (
  <Surface>
    <History
      title="Usable capacity"
      unit="slots"
      data={s.slots}
      form="step"
      source="Scheduler"
      note="Coverage ended after 40 minutes."
    />
  </Surface>
)
export const GroupedBars = () => (
  <Surface>
    <Chart
      title="Overdue by step"
      finding={<>Same 45 min limit · Hour ending {at(60)} and preceding hour · All lanes</>}
    >
      <Plot
        options={() => ({
          height: 230,
          marginLeft: 110,
          x: { zero: true, ticks: 4, label: null },
          y: { label: null },
          marks: [
            P.barX(
              overdue.flatMap(([name, n], i) => [
                [name + ' now', n],
                [name + ' prior', s.depth[i]],
              ]),
              { y: (d) => d[0], x: (d) => d[1], fill: (_, i) => (i % 2 ? neutral : ink) },
            ),
          ],
        })}
      />
      <Values
        caption="Overdue issues"
        headers={['Step', 'Now', 'Prior']}
        rows={overdue.map(([name, n], i) => [
          name,
          <CountBadge value={n} />,
          <CountBadge value={s.depth[i]} />,
        ])}
      />
    </Chart>
  </Surface>
)
export const BuildBullet = () => (
  <Surface>
    <Chart
      title="Completed builds"
      finding={
        <>
          Last hour to {at(60)} · Completed <CountBadge value={18} /> · Quota{' '}
          <CountBadge value={24} />
        </>
      }
    >
      <Plot
        options={() => ({
          height: 110,
          marginRight: 24,
          x: { domain: [0, 30], ticks: 4 },
          marks: [
            P.barX([18], { fill: ink, insetTop: 16, insetBottom: 16 }),
            P.ruleX([24], { stroke: neutral, strokeWidth: 3 }),
          ],
        })}
      />
    </Chart>
  </Surface>
)
export const QueueRange = () => (
  <Surface>
    <div className="range">
      <RangeIndicator name="Review" value={38} target={45} lastGood={exampleTimes.lastGood} />
      <RangeIndicator name="Merge" value={22} target={45} lastGood={exampleTimes.lastGood} />
    </div>
  </Surface>
)
export const SlotMeter = () => (
  <Surface>
    <Capacity total={24} />
  </Surface>
)
export const ZeroCapacity = () => (
  <Surface>
    <Capacity total={0} />
  </Surface>
)
export const DurationHistogram = () => (
  <Surface>
    <Chart
      title="Build duration · minutes"
      finding={<>55 builds in the day ending {at(60)}. Each bin includes its lower edge only.</>}
    >
      <Plot
        options={() => ({
          height: 220,
          marginRight: 24,
          x: { ticks: 4, label: null },
          y: { ticks: 4, label: null },
          marks: [
            P.rectY(bins, {
              x1: (_, i) => 5 * i,
              x2: (_, i) => 5 * i + 5,
              y: (d) => d,
              fill: neutral,
              stroke: 'var(--afakt-color-surface-level-1)',
            }),
          ],
        })}
      />
      <Values
        caption="Builds by duration"
        headers={['Minutes', 'Builds']}
        rows={bins.map((n, i) => [i * 5 + '–' + (i + 1) * 5, <CountBadge value={n} />])}
      />
    </Chart>
  </Surface>
)
export const SlotHoursArea = () => (
  <Surface>
    <History
      title="Occupied capacity"
      source="Scheduler"
      form="area"
      data={s.occupied}
      unit="slots"
      note="3 slot-hours over 40 covered minutes. The middle 20 minutes are unknown."
    />
  </Surface>
)
