import React from 'react'

export function Combobox({ label, options, ...props }: Omit<React.ComponentProps<'input'>, 'className' | 'type' | 'list'> & {
  /** The visible label above the field. */
  label: string
  /** The suggestions, in order. A reader can also type another value. */
  options: string[]
}) {
  const id = React.useId()
  return (
    <label className="rx-stack">
      {label}
      <span className="reticle">
        <input {...props} className="rx-input" type="text" list={id} />
      </span>
      <datalist id={id}>{options.map(option => <option key={option} value={option}>{option}</option>)}</datalist>
    </label>
  )
}
