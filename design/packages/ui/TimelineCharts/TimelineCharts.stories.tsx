import * as P from '@observablehq/plot'
import React from 'react'
import { Time, formatTime, useTimeZone } from '../Time/Time'
import { TimesSample as sample, TimesRunnerTime as runnerTime } from '@afakt/fixtures'
import { Chart, Plot, Values, ink } from '../Charts/Charts'
export default { tags: ['draft'], title: 'Data visualization/Timeline charts' }
const spans: [string, string, string, number, number][] = [
  ['Factory', 'Build 176', 'Complete', 0, 50],
  ['Build 176', 'Run 21', 'Complete', 2, 48],
  ['Run 21', 'Attempt 1', 'Failed', 4, 12],
  ['Run 21', 'Slot', 'Waiting', 15, 30],
  ['Run 21', 'Attempt 2', 'Passed', 30, 46],
  ['Platform', 'Incident', 'Recovered', 10, 28],
]
export const Default = () => {
  const { zone } = useTimeZone()
  return (
    <Chart
      title="Build 176 · Runner activity"
      finding={<>15 min waiting for a slot overlapped the incident by 13 min. Runner log · <Time iso={sample.start} />–<Time iso={sample.end} /> · All six intervals confirmed.</>}
    >
      <Plot options={width => ({
        height: 300, marginLeft: 90, marginRight: 48, marginBottom: 40,
        x: { ticks: width < 600 ? [0, 50] : [0, 10, 20, 30, 40, 50],
          tickFormat: t => formatTime(runnerTime(t), zone), label: null },
        y: { domain: spans.map(d => d[1]), label: null },
        marks: [
          P.barX(spans, { x1: d => d[3], x2: d => d[4], y: d => d[1],
            stroke: ink, fill: d => d[2] === 'Waiting' ? 'none' : ink }),
          P.ruleX([20], { stroke: 'var(--afakt-color-state-watch-fg)', strokeWidth: 2 }),
        ],
      })} />
      <p>Open bar · Waiting for a slot. Vertical line · Acknowledged <Time iso={sample.deploy} />.</p>
      <Values
        caption="Runner log"
        headers={[
          'Parent',
          'Item',
          'State',
          'Start',
          'End',
          'Elapsed',
          'Gaps',
          'Evidence',
        ]}
        rows={spans.map(([p, n, s, a, b], i) => [
          p,
          n,
          s,
          <Time iso={runnerTime(a)} />,
          <Time iso={runnerTime(b)} />,
          b - a + ' min',
          i === 4 ? '3 min before slot wait' : 'None',
          <a href={'#log' + i}>{n} log</a>,
        ])}
      />
      <ol>
        {spans.map(([, n, s, , b], i) => (
          <li key={n} id={'log' + i}>
            <Time iso={runnerTime(b)} /> · {n} · {s}
          </li>
        ))}
      </ol>
    </Chart>
  )
}

import { Surface } from '@afakt/fixtures'
import { SbC33DatavizStatesActivity as activity, SbC33DatavizStatesLive as live, type SbC33DatavizStatesSpan as Span } from '@afakt/fixtures'
import { at, useClock } from '@afakt/fixtures'
import { neutral } from '../Charts/Charts'
function Tracks({ rows }: { rows: Span[] }) {
  const clock = useClock()
  const id = React.useId()
  const points = rows.filter((r) => r[3] === r[4])
  const spans = rows.filter((r) => r[3] !== r[4])
  return (
    <Chart
      title="Runner pool · One hour"
      finding={
        rows === live
          ? 'Open circles mark running work. Contact with Run 34 stopped after 17 minutes.'
          : 'Build 218 waited 9 minutes across two overlapping requests. Arrows mark work outside the window.'
      }
    >
      <p>Outline · Waiting. Diamond · Event. Observation {at(60)}.</p>
      <Plot
        options={(width) => ({
          height: rows.length * 38 + 72,
          marginLeft: 104,
          marginRight: 48,
          marginTop: 44,
          x: {
            axis: 'top',
            domain: [0, 60],
            ticks: width < 540 ? [0, 60] : [0, 20, 40, 60],
            tickFormat: clock,
            label: null,
            grid: true,
          },
          y: { domain: rows.map((r) => r[1]), label: null },
          marks: [
            P.barX(spans, {
              x1: (d) => Math.max(0, d[3]),
              x2: (d) => Math.min(d[4], 60),
              y: (d) => d[1],
              insetTop: 6,
              insetBottom: 6,
              fill: (d) => (d[2] === 'Waiting' ? 'none' : neutral),
              stroke: ink,
            }),
            P.dot(points, { x: (d) => d[3], y: (d) => d[1], symbol: 'diamond', fill: ink, r: 5 }),
            P.dot(
              spans.filter((r) => r[2] === 'Running'),
              { x: 60, y: (d) => d[1], fill: 'var(--afakt-color-surface-level-1)', stroke: ink, r: 8 },
            ),
            P.text(
              spans.filter((r) => r[3] < 0),
              { x: 0, y: (d) => d[1], text: () => '←', dx: 7, fill: 'var(--afakt-color-surface-canvas)' },
            ),
            P.text(
              spans.filter((r) => r[4] > 60),
              { x: 60, y: (d) => d[1], text: () => '→', dx: 10 },
            ),
          ],
        })}
      />
      <Values
        caption="Scheduler evidence"
        headers={['Item', 'Parent', 'State', 'Start', 'End', 'Elapsed', 'Gaps', 'Evidence']}
        rows={rows.map(([parent, item, state, a, b, note], i) => [
          item,
          parent,
          state,
          at(a),
          state === 'Running' ? 'Open' : state === 'Contact lost' ? <>Last seen {at(b)}</> : at(b),
          b - a + ' min',
          note,
          <a href={'#' + id + i}>Receipt {i + 1}</a>,
        ])}
      />
      <ol>
        {rows.map(([, item, state, , b, note], i) => (
          <li key={item} id={id + i}>
            {at(b)} · {item} · {state} · {note}
          </li>
        ))}
      </ol>
    </Chart>
  )
}
export const ConcurrentAttempts = () => (
  <Surface>
    <Tracks rows={activity} />
  </Surface>
)
export const OpenAndUnknown = () => (
  <Surface>
    <Tracks rows={live} />
  </Surface>
)
export const PointReceipts = () => (
  <Surface>
    <ol>
      {activity
        .filter((r) => r[3] === r[4])
        .sort((a, b) => a[3] - b[3])
        .map((r) => (
          <li key={r[1]}>
            <Time date iso={runnerTime(r[3])} /> · {r[0]} · {r[2]}
          </li>
        ))}
    </ol>
  </Surface>
)
