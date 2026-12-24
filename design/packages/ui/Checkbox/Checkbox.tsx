import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Checkbox as R } from 'radix-ui'
import './Checkbox.css'
import '../Controls/Controls.css'

export function Checkbox({
  children,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  /** The label beside the box. */
  children?: React.ReactNode
}) {
  return (
    <label className="rx-row">
      <span className="reticle">
        <R.Root className="rx-control rx-checkbox" {...props}>
          <R.Indicator />
        </R.Root>
      </span>
      <RecordText>{children}</RecordText>
    </label>
  )
}
