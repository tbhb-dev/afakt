import React from 'react'
import { Time, formatTime, useTimeZone } from '@afakt/ui'
import { sample } from './times'
import { AlarmBadge } from '@afakt/ui'
import { Sparkline } from '@afakt/ui'
import * as P from '@observablehq/plot'
import { Chart, Plot, Values, ink, neutral, referenceInk } from '@afakt/ui'
const samples = [30, 35, 41, 54, 63, 49, 42]
const prior = [22, 29, 33, 38, 41, 36, 30]
const halfHourPrior = [30, 35, 41, 54]
const names = ['Current hour', 'Previous hour']
const times = [sample.start, sample.incident, sample.deploy, sample.midpoint, sample.lastGood, sample.end, sample.reported]
export function QueueTrend({
  mode,
}: {
  mode: 'trend' | 'legend' | 'freshness' | 'events' | 'dashboard'
}) {
  const { zone } = useTimeZone()
  const [visible, set] = React.useState([true, true])
  const [zoom, toggle] = React.useState(false)
  const legend = mode === 'legend',
    stale = mode === 'freshness',
    events = mode === 'events'
  const start = zoom ? 3 : 0
  const series = [
    stale ? [30, 35, null, 54, 63, null, null] : samples,
    zoom ? [0, 0, 0, ...halfHourPrior] : prior,
  ]
  const labels = zoom ? ['Current 30 min', 'Previous 30 min'] : names
  const shown = labels.filter(
    (_, i) => visible[i] && (i === 0 || legend || mode === 'trend'),
  )
  return (
    <Chart
      title={
        mode === 'dashboard'
          ? 'Factory · Where has work stopped?'
          : 'Build queue · Oldest wait (min)'
      }
      finding={
        stale
          ? <>Unknown at <Time iso={sample.reported} /> · Historical 63 min at <Time iso={sample.lastGood} />. Stale after 15 min. Partial coverage 4/7. Refresh the runner feed before dispatch.</>
          : zoom
            ? '42 min · Down 12 min in 30 minutes · 4/4 readings'
            : '42 min · Up 12 min in one hour · 18 min to the 60 min limit · 7/7 readings'
      }
    >
      <p>
        Runner feed · <Time iso={times[start]} />–<Time iso={sample.reported} /> · 10 min snapshots · Limit ≥ 60
        min
      </p>
      {mode === 'dashboard' && (
        <>
          <h3>Review · 5 min to reassign before the release slips</h3>
          <AlarmBadge
            priority={2}
            count="1 PR"
            cause="Review stalled · 55 min against a 60 min limit"
          />
          <a href="#review">Open stalled review · SG-179</a>
          <Sparkline
            values={[3, 4, 5, 7, 6, 8, 9]}
            label="Review backlog"
            unit="PRs"
            target={6} reported={sample.reported}
          />
          <h3>Build queue · Oldest wait (min)</h3>
        </>
      )}
      {mode === 'trend' && (
        <button onClick={() => toggle(!zoom)}>
          {zoom ? 'Full hour' : 'Last 30 minutes'}
        </button>
      )}
      {events && (
        <>
          <AlarmBadge
            priority={2}
            count="2 hosts"
            cause="Reassign builds before delivery slips"
          />
          <a href="#deploy"><Time iso={sample.deploy} /> · Deployment r42</a>
        </>
      )}
      {legend && (
        <div className="row">
          {names.map((n, i) => (
            <label key={n}>
              <input
                type="checkbox"
                checked={visible[i]}
                onChange={() => set(visible.map((v, j) => (j === i ? !v : v)))}
              />
              <span aria-hidden>{i ? '─■─' : '━●━'}</span>
              {n}
            </label>
          ))}
        </div>
      )}
      {legend && (
        <div role="status">{shown.join(' · ') || 'No series selected'}</div>
      )}
      {!shown.length && (
        <button onClick={() => set([true, true])}>Show all</button>
      )}
      <Plot options={width => ({
        height: 280, marginRight: 55, marginLeft: 46, marginBottom: 36,
        x: { domain: [start, 6], tickPadding: 10, ticks: width < 680 ? [start, 6] : times.map((_, i) => i).slice(start),
          tickFormat: i => formatTime(times[i], zone), label: null },
        y: { domain: [0, 90], ticks: [0, 30, 60, 90], label: null },
        marks: [
          P.ruleY([0, 30, 90], { stroke: 'var(--afakt-color-border-default)' }),
          P.ruleY([60], { stroke: referenceInk, strokeDasharray: 'var(--afakt-chart-reference-setpoint-dash)' }),
          P.text(['Limit'], { x: 6, y: 60, dx: 8, textAnchor: 'start', fill: referenceInk }),
          ...series.flatMap((values, j) => {
            if (!shown.includes(labels[j])) return []
            const points = values.map((wait, i) => ({ i, wait })).slice(start)
            const color = j ? neutral : ink
            return [
              P.line(points, { x: 'i', y: 'wait', stroke: color, strokeWidth: j ? 2 : 3 }),
              P.dot(points, { x: 'i', y: 'wait', fill: color, symbol: j ? 'square' : 'circle', r: 4 }),
              !stale ? P.text([String(values[6])], { x: 6, y: values[6]!, dx: 18, fill: color }) : null,
            ]
          }),
          stale ? P.text(['Last good'], { x: 4, y: 76 }) : null,
          stale ? P.text(['Unknown'], { x: 5, y: 30 }) : null,
          events ? P.ruleX([2, 4], { stroke: neutral, strokeDasharray: '3 4' }) : null,
          events ? P.text(['Deploy'], { x: 2, y: 80 }) : null,
          events ? P.text(['◆ P2'], { x: 4, y: 80, fill: 'var(--afakt-color-alarm-medium-fg)' }) : null,
        ],
      })} />
      {events && (
        <div id="deploy">
          <p><Time iso={sample.deploy} /> · r42 rolled out to two runners. Cause unconfirmed.</p>
          <details>
            <summary><Time iso={sample.lastGood} /> · Capacity incident · 2 hosts</summary><Time iso={sample.acknowledged} />
            · Ada Chen acknowledged. Still active.{' '}
            <a href="#guide">Reassign by <Time iso={sample.reassign} /></a>
            <p id="guide">Move waiting jobs to the standby pool.</p>
          </details>
        </div>
      )}
      {mode === 'dashboard' && (
        <article id="review">
          <h3>SG-179 · Review</h3>
          <p>Sam Park · Release feed timeout · Retry after feed recovery</p>
        </article>
      )}
      {shown.length > 0 && (
        <Values
          caption={
            <>Runner observations · Limit 60 min{shown.includes(labels[1])
              ? zoom
                ? <> · Prior <Time iso={sample.start} />–<Time iso={sample.midpoint} /></>
                : <> · Prior <Time iso={sample.priorStart} />–<Time iso={sample.start} /></>
              : ''}</>
          }
          headers={['Time', ...shown.map((n) => n + ' (min)'), 'Source']}
          rows={times
            .slice(start)
            .map((t, k) => [
              <Time iso={t} />,
              ...shown.map(
                (n) => series[labels.indexOf(n)][k + start] ?? 'Missing',
              ),
              'Runner · Observation',
            ])}
        />
      )}
    </Chart>
  )
}
