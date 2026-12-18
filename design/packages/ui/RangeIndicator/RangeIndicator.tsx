import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Time } from '../Time/Time'
import '../Designed/Designed.css'
export function RangeIndicator({
  lastGood,
  name,
  value,
  target,
  unit = 'min',
}: {
  lastGood: string
  name: string
  value: number | null
  unit?: 'min' | 'slots'
  target?: number | [number, number]
}) {
  const x = (n: number) => 10 + Math.min(60, Math.max(0, n)) * 5
  return (
    <div>
      <div className="row">
        <strong><RecordText>{name}</RecordText></strong>
        <span>{value === null
          ? <>Unknown · Last good <Time iso={lastGood} /></>
          : <RecordText>{(value > 60
              ? 'Above scale ↑ '
              : value < 0
                ? 'Below scale ↓ '
                : '') +
            value +
            ' ' + unit}</RecordText>}
        {' '}·{' '}
        <RecordText>{target === undefined
          ? 'Target unset'
          : Array.isArray(target)
            ? 'Normal ' + target.join('–') + ' ' + unit
            : unit === 'slots'
              ? 'Demand ' + target + ' slots'
              : 'Idle limit ≥ ' + target + ' min'}</RecordText></span>
      </div>
      <svg aria-hidden viewBox="0 0 320 44" width="100%">
        <path stroke="currentColor" d="M10 24H310" />
        {target !== undefined && (
          <path
            fill="none"
            stroke="var(--afakt-color-chart-reference-setpoint)"
            strokeDasharray="var(--afakt-chart-reference-setpoint-dash)"
            strokeWidth="2"
            d={
              Array.isArray(target)
                ? 'M' + x(target[0]) + ' 30V20H' + x(target[1]) + 'V30'
                : 'M' + x(target) + ' 14V32'
            }
          />
        )}
        {value !== null && (
          <path fill="currentColor" d={'M' + x(value) + ' 22l-7 -12h14Z'} />
        )}
      </svg>
      <div style={{ display: 'flex', justifyContent: 'space-between' }}>
        <span><RecordText>{'0 ' + unit}</RecordText></span>
        <span><RecordText>{'60 ' + unit}</RecordText></span>
      </div>
    </div>
  )
}
