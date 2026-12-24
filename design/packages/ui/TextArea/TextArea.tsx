import React from 'react'

export function TextArea({ label, ...props }: Omit<React.ComponentProps<'textarea'>, 'className'> & {
  /** The visible label above the field. */
  label: string
}) {
  return (
    <label className="rx-stack">
      {label}
      <span className="reticle">
        <textarea {...props} className="rx-input" />
      </span>
    </label>
  )
}
