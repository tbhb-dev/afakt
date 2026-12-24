import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { RadioGroup as R } from 'radix-ui'
import './RadioGroup.css'
import '../Controls/Controls.css'

export function RadioGroup({
  options,
  invalid,
  ...props
}: Omit<React.ComponentProps<typeof R.Root>, 'children'> & {
  /** The choices, in order. Each text is both the label and the value. */
  options: string[]
  /** Marks the group as invalid. */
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
