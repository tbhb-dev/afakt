import { RecordText } from '../_lib/record-text'
import { floatingGap } from '../_lib/space'
import React from 'react'
import { DropdownMenu as R } from 'radix-ui'
import './dropdown-menu.css'
import '../_lib/controls.css'

export function DropdownMenu({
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
