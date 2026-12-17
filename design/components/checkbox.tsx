import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Checkbox as R } from 'radix-ui'
import './checkbox.css'
import '../_lib/controls.css'

export function Checkbox({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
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
