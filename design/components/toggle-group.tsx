import { RecordText } from '../_lib/record-text'
import React from 'react'
import { ToggleGroup as R } from 'radix-ui'
import './toggle-group.css'
import '../_lib/controls.css'

export function ToggleGroup({
  options,
  invalid,
  ...props
}: (R.ToggleGroupSingleProps | R.ToggleGroupMultipleProps) & {
  options: string[]
  invalid?: boolean
}) {
  return (
    <R.Root className="rx-toggle-group" aria-invalid={invalid} {...props}>
      {options.map((option) => (
        <span className="reticle" key={option}>
          <R.Item className="rx-control" value={option}>
            <RecordText>{option}</RecordText>
          </R.Item>
        </span>
      ))}
    </R.Root>
  )
}
