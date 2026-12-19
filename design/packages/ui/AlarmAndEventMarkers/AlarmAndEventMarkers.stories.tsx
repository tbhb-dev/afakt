import React from 'react'
import { QueueTrend } from '@afakt/fixtures'
export default { tags: ['draft'], title: 'Data visualization/Alarm and event markers' }
export const Default = () => <QueueTrend mode="events" />

import { Surface } from '@afakt/fixtures'
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink, neutral } from '../Charts/Charts'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { at, trace, useClock } from '@afakt/fixtures'
import { SbC33DatavizStatesPauses as pauses, SbC33DatavizStatesSeries as s } from '@afakt/fixtures'
function Events({ flood = false, recovered = false }: { flood?: boolean; recovered?: boolean }) {
  const clock = useClock()
  const id = React.useId()
  return (
    <Chart
      title="Runner pool · Oldest wait in minutes"
      finding={<>Deploy at {at(10)}. Queue delay followed the deploy. Cause unconfirmed.</>}
    >
      <AlarmBadge
        priority={1}
        cause={recovered ? 'Cooling restored' : 'Cooling lost · Isolate pool'}
        count="8 hosts"
      />
      {flood && (
        <AlarmBadge priority={2} cause="Signing key expires · Rotate key" count="2 releases" />
      )}
      <p>
        {recovered ? 'Recovery confirmed' : 'Active · Acknowledged'} {at(recovered ? 50 : 30)} ·
        Onset {at(20)}
      </p>
      <Plot
        options={() => ({
          height: flood ? 134 : 100,
          marginLeft: 52,
          marginRight: 48,
          marginTop: 16,
          marginBottom: 14,
          x: { axis: null, domain: [0, 6] },
          y: { domain: flood ? ['Event', 'P1', 'P2'] : ['Event', 'P1'], label: null },
          marks: [
            P.tickX([1], { x: (d) => d, y: () => 'Event', stroke: neutral }),
            P.dot([2], {
              x: (d) => d,
              y: () => 'P1',
              symbol: 'triangle',
              fill: 'var(--afakt-color-alarm-high-fg)',
              r: 6,
            }),
            P.dot(flood ? [2] : [], {
              x: (d) => d,
              y: () => 'P2',
              symbol: 'diamond',
              fill: 'var(--afakt-color-state-watch-fg)',
              r: 5,
            }),
            P.dot(recovered ? [5] : [], { x: (d) => d, y: () => 'P1', stroke: ink, r: 6 }),
          ],
        })}
      />
      <Plot
        options={() => ({
          height: 190,
          marginLeft: 52,
          marginRight: 48,
          marginBottom: 38,
          x: { tickPadding: 10, ticks: [0, 6], tickFormat: (i) => clock(i * 10), label: null },
          y: { zero: true, ticks: 4, label: null },
          marks: trace(s.queue),
        })}
      />
      <a href={'#' + id}>Deploy · {at(10)}</a>
      <details open={flood}>
        <summary>Incident records and guidance</summary>
        <Values
          caption="Onset and response"
          headers={['Onset', 'Scope', 'Consequence', 'Owner', 'Deadline', 'Guidance']}
          rows={[
            [
              at(20),
              'Linux · Cooling',
              'Host shutdown',
              'Ada Chen',
              at(35),
              <a href={'#' + id + 'cool'}>Isolate</a>,
            ],
            ...(flood
              ? [
                  [
                    at(20),
                    'Signing',
                    'Release blocked',
                    'Sam Park',
                    at(55),
                    <a href={'#' + id + 'sign'}>Rotate</a>,
                  ],
                ]
              : []),
          ]}
        />
        <p id={id + 'cool'}>Drain the pool and verify cooling before restart.</p>
        {flood && <p id={id + 'sign'}>Replace the signing key and verify both releases.</p>}
      </details>
      <p id={id}>
        Release feed · Canary deployed at {at(10)} · All seven queue samples confirmed. Peak 67 min
        at {at(30)}.
      </p>
    </Chart>
  )
}
export const AlarmFlood = () => (
  <Surface page="Active alarms">
    <Events flood />
  </Surface>
)
export const AcknowledgedActive = () => (
  <Surface page="Active alarms">
    <Events />
  </Surface>
)
export const ConfirmedRecovery = () => (
  <Surface page="Active alarms">
    <Events recovered />
  </Surface>
)
export const ReportingInterruptions = () => (
  <Surface page="Active alarms">
    <Chart title="Reporting interruptions" finding="Silence leaves recovery unconfirmed.">
      <div className="unknown">
        <AlarmBadge
          priority={3}
          cause="Pool sensor"
          count="1 host"
          ruleDetails="Ada Chen · Scheduled host maintenance"
          mode={<>Out of service · Sensor service until {at(58)}</>}
        />
      </div>
      <Plot
        options={() => ({
          height: 170,
          marginLeft: 94,
          marginRight: 22,
          x: { domain: [0, 60], ticks: 3, label: null },
          y: { label: null },
          marks: [
            P.barX(pauses, {
              x1: (d) => d[3],
              x2: (d) => d[4],
              y: (_, i) => ['Shelved', 'Policy', 'Out of service'][i],
              fill: 'none',
              stroke: neutral,
              strokeDasharray: '4 3',
            }),
          ],
        })}
      />
      <Values
        caption="Minutes since window start · Reporting log"
        headers={['State', 'Actor or rule', 'Reason', 'Start', 'Return']}
        rows={pauses.map(([name, actor, reason, a, b]) => [name, actor, reason, at(a), at(b)])}
      />
    </Chart>
  </Surface>
)
