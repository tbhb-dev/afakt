import React from 'react'

export function TextField({ label, ...props }: Omit<React.ComponentProps<'input'>, 'className' | 'type'> & {
  /** The visible label above the field. */
  label: string
}) {
  return (
    <label className="rx-stack">
      {label}
      <span className="reticle">
        <input {...props} className="rx-input" type="text" />
      </span>
    </label>
  )
}
