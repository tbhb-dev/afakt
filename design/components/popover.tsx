import { RecordText } from '../_lib/record-text'
import { floatingGap } from '../_lib/space'
import React from 'react'
import { Popover as R } from 'radix-ui'
import './popover.css'
import '../_lib/controls.css'

export function Popover({
  label,
  children,
  disabled,
  defaultOpen,
}: {
  label: string
  children: React.ReactNode
  disabled?: boolean
  defaultOpen?: boolean
}) {
  return (
    <R.Root defaultOpen={defaultOpen}>
      <span className="reticle">
        <R.Trigger className="rx-control" disabled={disabled}>
          <RecordText>{label} details</RecordText>
        </R.Trigger>
      </span>
      <R.Portal>
        <R.Content
          sideOffset={floatingGap()}
          className="rx-panel rx-popover"
          aria-label={label}
        >
          {children}
          <span className="reticle"><R.Close className="rx-control">Close</R.Close></span>
        </R.Content>
      </R.Portal>
    </R.Root>
  )
}
