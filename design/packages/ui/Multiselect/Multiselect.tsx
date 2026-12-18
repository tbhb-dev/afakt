import React from 'react'

export function Multiselect({ label, options, ...props }: React.ComponentProps<'select'> & {
  label: string
  options: string[]
}) {
  return (
    <label className="rx-stack">
      {label}
      <span className="reticle">
        <select {...props} className="rx-input" multiple>
          {options.map(option => <option key={option} value={option}>{option}</option>)}
        </select>
      </span>
    </label>
  )
}
