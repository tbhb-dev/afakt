import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Switch as R } from 'radix-ui'
import './switch.css'
import '../_lib/controls.css'

export function Switch({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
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
