import React from 'react'

export function NumberInput({ label, unit, min, max, ...props }: Omit<React.ComponentProps<'input'>, 'className' | 'type'> & {
  /** The visible label above the field. The range and unit follow it. */
  label: string
  /** The unit to show after the range, such as `min`. */
  unit: string
  /** The lowest number the field accepts. */
  min: number
  /** The highest number the field accepts. */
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
