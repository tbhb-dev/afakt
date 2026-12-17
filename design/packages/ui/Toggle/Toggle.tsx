import { RecordText } from '../RecordText/RecordText'
import React from 'react'
import { Toggle as R } from 'radix-ui'
import './Toggle.css'
import '../Controls/Controls.css'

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
