import { floatingGap } from '@afakt/tokens'
import { tokens } from '@afakt/tokens'
import React from 'react'
import { Tooltip as T } from 'radix-ui'
import './Tooltip.css'
export function Tooltip({
  text,
  children,
  defaultOpen = false,
}: {
  text: string
  children: React.ReactElement
  defaultOpen?: boolean
}) {
  return (
    <T.Provider delayDuration={parseFloat(tokens.base.duration[240].$value)}>
      <T.Root defaultOpen={defaultOpen}>
        <T.Trigger asChild>{children}</T.Trigger>
        <T.Portal>
          <T.Content className="tip" side="right" sideOffset={floatingGap()}>
            {text}
          </T.Content>
        </T.Portal>
      </T.Root>
    </T.Provider>
  )
}
