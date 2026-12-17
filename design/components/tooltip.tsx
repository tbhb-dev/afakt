import { floatingGap } from '../_lib/space'
import tokens from '../foundation/tokens.json'
import React from 'react'
import { Tooltip as T } from 'radix-ui'
import './tooltip.css'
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
    <T.Provider delayDuration={tokens.tbhbdev.motion.entry.$value.value}>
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
