import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Switch as R } from 'radix-ui'
import './Switch.css'
import '../Controls/Controls.css'

export function Switch({
  children,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  /** The label beside the switch. */
  children?: React.ReactNode
}) {
  return (
    <label className="rx-row">
      <span className="reticle">
        <R.Root className="rx-control rx-switch" {...props}>
          <R.Thumb />
        </R.Root>
      </span>
      <RecordText>{children}</RecordText>
    </label>
  )
}
