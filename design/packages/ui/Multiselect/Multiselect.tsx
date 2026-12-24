import React from 'react'

export function Multiselect({ label, options, ...props }: Omit<React.ComponentProps<'select'>, 'className' | 'multiple' | 'children'> & {
  /** The visible label above the list. */
  label: string
  /** The choices, in order. Each text is both the label and the value. */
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
