import React from 'react'

export function TextArea({ label, ...props }: React.ComponentProps<'textarea'> & {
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
