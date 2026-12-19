import React from 'react'
import { QueueTrend } from '@afakt/fixtures'
export default { tags: ['draft'], title: 'Data visualization/Legends' }
export const Default = () => <QueueTrend mode="legend" />

import { Surface } from '@afakt/fixtures'
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink, neutral } from '../Charts/Charts'
import { trace, at, useClock, History } from '@afakt/fixtures'
import { SbC33DatavizStatesAgesByLane as agesByLane, SbC33DatavizStatesLanes as lanes, SbC33DatavizStatesSeries as s } from '@afakt/fixtures'
import { AlarmBadge } from '../AlarmBadge/AlarmBadge'
import { interaction } from '@afakt/fixtures'
function Key({ size = 2, empty = false }: { size?: number; empty?: boolean }) {
  const clock = useClock()
  const names = lanes.slice(0, size)
  const [shown, set] = React.useState(names.map(() => !empty))
  const visible = names.filter((_, i) => shown[i])
  return (
    <Chart
      title="Oldest queue age · minutes"
      finding={<>Source {at(60)} · Limit ≥ 60 min · Target 30 min · Normal 15–45 min</>}
    >
      <AlarmBadge priority={2} cause="Move blocked builds before release" count="2 runners" />
      <div className="key">
        {names.map((name, i) => (
          <label key={name}>
            <input
              type="checkbox"
              checked={shown[i]}
              onChange={() => set(shown.map((v, j) => (i === j ? !v : v)))}
            />
            <svg aria-hidden viewBox="0 0 32 12" fill={i % 2 ? neutral : ink}>
              <path
                d="M0 6H32"
                stroke={i % 2 ? neutral : ink}
                strokeDasharray={i % 2 ? '6 4' : undefined}
              />
              {i % 2 ? <rect x="13" y="3" width="6" height="6" /> : <circle cx="16" cy="6" r="3" />}
            </svg>
            {name}
          </label>
        ))}
      </div>
      <p role="status">{visible.join(' · ') || 'No series selected'}</p>
      {!visible.length && <button onClick={() => set(names.map(() => true))}>Show all</button>}
      {names.map(
        (name, i) =>
          i % 2 === 0 &&
          (shown[i] || shown[i + 1]) && (
            <div key={name}>
              {names
                .slice(i, i + 2)
                .filter((_, j) => shown[i + j])
                .join(' / ')}
              <Plot
                options={() => ({
                  height: 180,
                  marginLeft: 48,
                  marginRight: 48,
                  marginBottom: 34,
                  x: {
                    tickPadding: 10,
                    domain: [0, 6],
                    ticks: [0, 6],
                    tickFormat: (i) => clock(i * 10),
                    label: null,
                  },
                  y: { domain: [0, 75], ticks: 4, label: null },
                  marks: [
                    P.ruleY([15, 45], { stroke: neutral, strokeDasharray: '1 4' }),
                    P.ruleY([30, 60], { stroke: neutral }),
                    ...[i, i + 1].flatMap((j) => (shown[j] ? trace(agesByLane[j], !!(j % 2)) : [])),
                  ],
                })}
              />
            </div>
          ),
      )}
      {!!visible.length && (
        <Values
          caption="Queue monitor · minutes"
          headers={['Time', ...visible]}
          rows={s.queue.map((_, i) => [
            at(i * 10),
            ...agesByLane
              .slice(0, size)
              .filter((_, j) => shown[j])
              .map((row) => row[i] ?? 'Missing'),
          ])}
        />
      )}
    </Chart>
  )
}
export const SingleTrace = () => (
  <Surface>
    <History title="Build queue" data={s.queue} />
  </Surface>
)
export const EndLabels = () => (
  <Surface>
    <Chart
      title="Queue age · minutes"
      finding={<>One hour to {at(60)} · Build 31 min, Author 19 min · All readings</>}
    >
      <Plot
        options={() => ({
          height: 220,
          marginBottom: 36,
          marginLeft: 48,
          marginRight: 88,
          x: { tickPadding: 10, ticks: [0, 6], tickFormat: (i) => i * 10 + ' min', label: null },
          y: { zero: true, ticks: 4, label: null },
          marks: [
            ...trace(s.queue),
            ...trace(s.prior, true),
            P.text(['Build', 'Author'], {
              x: 6,
              y: (_, i) => (i ? 19 : 31),
              text: (d) => d,
              dx: 10,
              textAnchor: 'start',
            }),
          ],
        })}
      />
    </Chart>
  </Surface>
)
export const ManySeries = () => (
  <Surface>
    <Key size={6} />
  </Surface>
)
export const NoSeriesSelected = () => (
  <Surface>
    <Key empty />
  </Surface>
)
export const KeyboardFocus = {
  render: () => (
    <Surface>
      <Key />
    </Surface>
  ),
  play: interaction('.key input', 'focus'),
}
export const NarrowKey = () => (
  <Surface>
    <div className="narrow">
      <Key size={6} />
    </div>
  </Surface>
)
