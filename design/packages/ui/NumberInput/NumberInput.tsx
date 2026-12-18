import React from 'react'

export function NumberInput({ label, unit, min, max, ...props }: React.ComponentProps<'input'> & {
  label: string
  unit: string
  min: number
  max: number
}) {
  return (
    <label className="rx-stack">
      <span>{label} ({min}–{max} {unit})</span>
      <span className="reticle">
        <input {...props} className="rx-input" type="number" min={min} max={max} />
      </span>
    </label>
  )
}
