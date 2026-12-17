import { floatingGap } from '@afakt/tokens'
import React from 'react'
import '../Designed/Designed.css'
import { Tooltip as T } from 'radix-ui'
import '../Tooltip/Tooltip.css'
export function TermHelp({
  term,
  definition,
}: {
  term: string
  definition: string
}) {
  const [open, set] = React.useState(false)
  const touch = React.useRef(false)
  return (
    <T.Provider delayDuration={0}>
      <T.Root open={open} onOpenChange={set}>
        <span className="reticle">
          <T.Trigger
            aria-label={'Define ' + term}
            onPointerDown={(e) => {
              touch.current = e.pointerType === 'touch'
              if (touch.current) {
                e.preventDefault()
                set(!open)
              }
            }}
            onClick={(e) => {
              e.preventDefault()
              if (!touch.current) set(!open)
              touch.current = false
            }}
          >
            ?
          </T.Trigger>
        </span>
        <T.Portal>
          <T.Content
            className="tip term-tip"
            collisionPadding={12}
            sideOffset={floatingGap()}
          >
            {definition}
          </T.Content>
        </T.Portal>
      </T.Root>
    </T.Provider>
  )
}
