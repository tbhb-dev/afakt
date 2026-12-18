import React from 'react'

export function TextField({ label, ...props }: React.ComponentProps<'input'> & {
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
