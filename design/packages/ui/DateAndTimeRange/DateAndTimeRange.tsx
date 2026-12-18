import React from 'react'

export function DateAndTimeRange({ start, end, onChange }: {
  start: string
  end: string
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
