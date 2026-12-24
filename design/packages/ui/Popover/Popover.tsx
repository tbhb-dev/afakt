import { RecordText } from '../RecordText/RecordText'
import { floatingGap } from '@afakt/tokens'
import React from 'react'
import { Popover as R } from 'radix-ui'
import './Popover.css'
import '../Controls/Controls.css'

export function Popover({
  label,
  children,
  disabled,
  defaultOpen,
}: {
  /** What the popover is about. The button shows it before the word details, and it names the panel. */
  label: string
  /** The panel's content. */
  children: React.ReactNode
  /** Turns off the button that opens the panel. */
  disabled?: boolean
  /** Starts with the panel open. */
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
