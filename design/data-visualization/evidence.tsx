import React from 'react'
import * as P from '@observablehq/plot'
import { CountBadge } from './metro/primitives'
import { AppShell } from '../platforms/web/app-shell'
import { Time, formatTime, useTimeZone } from '../_lib/time'
import { runnerTime } from '../_lib/fixtures/times'
import { Chart, Plot, Values, ink, neutral } from './charts'
import '../_lib/disabled.css'
import './evidence.css'

export function Surface({
  children,
  page = 'Pull requests',
}: React.PropsWithChildren<{ page?: string }>) {
  return (
    <AppShell defaultCollapsed defaultCurrent={page} showHeading={false}>
      <div
        className="evidence"
        style={
          {
            '--tbhbdev-paper': ink,
            '--tbhbdev-dark': 'var(--tbhbdev-canvas)',
          } as React.CSSProperties
        }
      >
        {children}
      </div>
    </AppShell>
  )
}
export const at = (minute: number) => <Time iso={runnerTime(minute)} />
export function useClock() {
  const { zone } = useTimeZone()
  return (minute: number) => formatTime(runnerTime(minute), zone)
}
export type Samples = (number | null)[]
export function trace(data: Samples, secondary = false, step = false) {
  const stroke = secondary ? neutral : ink
  return [
    P.lineY(data, {
      x: (_, i) => i,
      y: (d) => d,
      stroke,
      strokeDasharray: secondary ? '6 4' : undefined,
      curve: step ? 'step-after' : 'linear',
    }),
    P.dot(data, {
      x: (_, i) => i,
      y: (d) => d,
      fill: stroke,
      symbol: secondary ? 'square' : 'circle',
    }),
  ]
}
export function History({
  title,
  data,
  unit = 'min',
  other,
  comparison = 'Previous hour',
  note,
  form,
  limit,
  interval = 10,
  source = 'Queue monitor',
  open = false,
}: {
  title: string
  data: Samples
  unit?: string
  other?: Samples
  comparison?: string
  note?: React.ReactNode
  form?: 'step' | 'area' | 'policy'
  limit?: number
  interval?: number
  source?: string
  open?: boolean
}) {
  const clock = useClock()
  const end = data.length - 1
  const minute = (i: number) => 60 - (end - i) * interval
  const latest = data.findLastIndex((v) => v != null)
  const count = data.filter((v) => v != null).length
  const prior = comparison.startsWith('Previous')
  return (
    <Chart
      title={title + ' · ' + unit}
      finding={
        <>
          {note}{' '}
          {latest < 0 ? (
            'No observation'
          ) : (
            <>
              Last confirmed {data[latest]} {unit} at {at(minute(latest))}.
            </>
          )}
        </>
      }
    >
      <p>
        {source} · {end * interval} min ending {at(60)} · Every {interval} min · Observed{' '}
        <CountBadge value={count} /> · Expected <CountBadge value={data.length} />
      </p>
      {limit != null && (
        <p>
          Limit ≥ {limit} {unit}
        </p>
      )}
      {other && <p>● Observed · ■ {comparison} (dashed)</p>}
      {count > 0 && (
        <Plot
          options={(w) => ({
            height: 220,
            marginLeft: 52,
            marginRight: 48,
            marginBottom: 36,
            marginTop: 16,
            x: {
              tickPadding: 10,
              domain: [0, end],
              ticks: w < 520 ? [0, end] : [0, Math.floor(end / 2), end],
              tickFormat: (i) => clock(minute(i)),
              label: null,
            },
            y: { zero: true, grid: true, ticks: 4, label: null },
            marks: [
              limit != null ? P.ruleY([limit], { stroke: neutral, strokeDasharray: '2 3' }) : null,
              form === 'area'
                ? P.areaY(data, { x: (_, i) => i, y: (d) => d, fill: neutral })
                : null,
              ...trace(data, false, form === 'step'),
              ...(other ? trace(other, true, form === 'policy') : []),
            ],
          })}
        />
      )}
      <details open={open}>
        <summary>Screen-reader table · {title}</summary>
        <Values
          caption={source + ' · ' + unit}
          headers={['Source time', 'Observation', ...(other ? [comparison] : []), 'Source']}
          rows={data.map((v, i) => [
            at(minute(i)),
            v ?? 'Missing',
            ...(other
              ? [
                  <>
                    {prior && at(minute(i) - end * interval)} {other[i] ?? 'Missing'}
                  </>,
                ]
              : []),
            source,
          ])}
        />
      </details>
    </Chart>
  )
}
