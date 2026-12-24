import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Select as R } from 'radix-ui'
import './Select.css'
import '../Controls/Controls.css'

export function Select({
  options,
  label = 'Host',
  placeholder = 'Choose host',
  invalid,
  ...props
}: Omit<React.ComponentProps<typeof R.Root>, 'children'> & {
  /** The choices, in order. Each text is both the label and the value. */
  options: string[]
  /** The control's name for a screen reader. It isn't visible. */
  label?: string
  /** The text to show before a reader chooses. */
  placeholder?: string
  /** Marks the control as invalid. */
  invalid?: boolean
}) {
  return (
    <R.Root {...props}>
      <span className="reticle">
        <R.Trigger
          className="rx-control rx-select"
          aria-label={label}
          aria-invalid={invalid}
        >
          <R.Value placeholder={placeholder} /> ▾
        </R.Trigger>
      </span>
      <R.Portal>
        <R.Content position="popper" className="rx-panel">
          <R.Viewport>
            {options.map((option) => (
              <span className="reticle" key={option}>
                <R.Item className="rx-item" value={option}>
                  <R.ItemText><RecordText>{option}</RecordText></R.ItemText>
                  <R.ItemIndicator> ✓</R.ItemIndicator>
                </R.Item>
              </span>
            ))}
          </R.Viewport>
        </R.Content>
      </R.Portal>
    </R.Root>
  )
}
