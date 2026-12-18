import React from 'react'

export function Combobox({ label, options, ...props }: React.ComponentProps<'input'> & {
  label: string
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
