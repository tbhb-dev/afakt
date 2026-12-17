import { RecordText } from '../_lib/record-text'
import React from 'react'
import { Toggle as R } from 'radix-ui'
import './toggle.css'
import '../_lib/controls.css'

export function Toggle({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
  return (
    <span className="reticle">
      <R.Root className="rx-control rx-toggle" {...props}>
        <RecordText>{children}</RecordText>
      </R.Root>
    </span>
  )
}
