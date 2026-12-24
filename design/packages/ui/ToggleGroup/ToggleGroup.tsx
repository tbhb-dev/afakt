import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { ToggleGroup as R } from 'radix-ui'
import './ToggleGroup.css'
import '../Controls/Controls.css'

export function ToggleGroup({
  options,
  invalid,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  /** Whether a reader can turn on one option or several. */
  type: 'single' | 'multiple'
  /** The choices, in order, in place of `children`. Each text is both the label and the value. */
  options: string[]
  /** Marks the group as invalid. */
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
