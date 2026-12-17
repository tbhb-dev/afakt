import { floatingGap } from '@afakt/tokens'
import React from 'react'
import { HoverCard as R } from 'radix-ui'
import './HoverCard.css'
import '../Controls/Controls.css'

export function HoverCard({
  label,
  children,
  defaultOpen,
}: {
  label: string
  children: React.ReactNode
  defaultOpen?: boolean
}) {
  return (
    <R.Root defaultOpen={defaultOpen} openDelay={0}>
      <span className="reticle">
        <R.Trigger className="rx-control" href={'#' + label}>
          {label}
        </R.Trigger>
      </span>
      <R.Portal>
        <R.Content sideOffset={floatingGap()} className="rx-panel rx-hover-card">
          {children}
        </R.Content>
      </R.Portal>
    </R.Root>
  )
}
