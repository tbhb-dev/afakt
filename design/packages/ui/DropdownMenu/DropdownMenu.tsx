import { RecordText } from '../RecordText/RecordText'
import { floatingGap } from '@afakt/tokens'
import React from 'react'
import { DropdownMenu as R } from 'radix-ui'
import './DropdownMenu.css'
import '../Controls/Controls.css'

export function DropdownMenu({
  label,
  children,
  disabled,
  defaultOpen,
}: {
  /** What the menu is for. The button shows it before the word actions, and it heads the menu. */
  label: string
  /** The items, built from `DropdownMenu` in `radix-ui`. */
  children: React.ReactNode
  /** Turns off the button that opens the menu. */
  disabled?: boolean
  /** Starts with the menu open. */
  defaultOpen?: boolean
}) {
  return (
    <R.Root defaultOpen={defaultOpen}>
      <span className="reticle">
        <R.Trigger className="rx-control" disabled={disabled}>
          <RecordText>{label} actions ▾</RecordText>
        </R.Trigger>
      </span>
      <R.Portal>
        <R.Content sideOffset={floatingGap()} className="rx-panel rx-dropdown-menu">
          <R.Label className="muted"><RecordText>{label}</RecordText></R.Label>
          {children}
        </R.Content>
      </R.Portal>
    </R.Root>
  )
}
