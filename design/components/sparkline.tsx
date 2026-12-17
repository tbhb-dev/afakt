import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Time } from '../_lib/time'
import { sample } from '../_lib/fixtures/times'
import './designed.css'
export function Sparkline({
  values,
  label,
  unit,
  target,
}: {
  values: (number | null)[]
  label: string
  unit: string
  target: number
}) {
  const valid = values.filter((v) => v !== null)
  const last = valid.at(-1)
  const direction =
    valid.length < 2
      ? 'Insufficient history'
      : last === valid[0]
        ? 'Steady'
        : last! > valid[0]
          ? 'Rising'
          : 'Falling'
  return (
    <div className="row">
      <div>
        <strong>
          {label} · <RecordText>{values.at(-1) ?? 'Unknown'}</RecordText> {unit}
        </strong>
        <br />
        Target <RecordText>{target}</RecordText> {unit} · <RecordText>{values.length - 1}</RecordText> hours to <Time iso={sample.reported} /> ·{' '}
        {direction} · <RecordText>{values.length - valid.length}</RecordText> missing hourly samples
      </div>
      {valid.length >= 2 && (
        <svg aria-hidden width="160" height="44" viewBox="0 0 160 44">
          <path
            stroke="currentColor"
            fill="none"
            strokeWidth="2"
            d={values
              .map((v, i) =>
                v === null
                  ? ''
                  : (values[i - 1] == null ? 'M' : 'L') +
                    (i * 158) / (values.length - 1) +
                    ' ' +
                    (42 - (v * 40) / Math.max(1, ...valid)),
              )
              .join(' ')}
          />
        </svg>
      )}
    </div>
  )
}
