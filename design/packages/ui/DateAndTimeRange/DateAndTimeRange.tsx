import React from 'react'

export function DateAndTimeRange({ start, end, onChange }: {
  /** The start, as local time in the format `2026-12-24T09:30`. */
  start: string
  /** The end, in the same format. */
  end: string
  /** Runs with both ends of the range when a reader changes either one. */
  onChange: (range: { start: string; end: string }) => void
}) {
  return (
    <fieldset className="rx-stack">
      <legend>Time range (local time)</legend>
      <label className="rx-stack">
        Start
        <span className="reticle">
          <input type="datetime-local" className="rx-input" required
            value={start} max={end} onChange={event => onChange({ start: event.target.value, end })} />
        </span>
      </label>
      <label className="rx-stack">
        End
        <span className="reticle">
          <input type="datetime-local" className="rx-input" required
            value={end} min={start} onChange={event => onChange({ start, end: event.target.value })} />
        </span>
      </label>
    </fieldset>
  )
}
