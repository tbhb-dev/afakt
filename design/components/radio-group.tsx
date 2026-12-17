import { RecordText } from '../_lib/record-text'
import React from 'react'
import { RadioGroup as R } from 'radix-ui'
import './radio-group.css'
import '../_lib/controls.css'

export function RadioGroup({
  options,
  invalid,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  options: string[]
  invalid?: boolean
}) {
  return (
    <R.Root className="rx-radio-group" aria-invalid={invalid} {...props}>
      {options.map((option) => (
        <R.Item className="rx-radio" key={option} value={option}>
          <R.Indicator />
          <RecordText>{option}</RecordText>
        </R.Item>
      ))}
    </R.Root>
  )
}
