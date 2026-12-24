import React from 'react'
import { ScrollArea as R } from 'radix-ui'
import './ScrollArea.css'
import '../Controls/Controls.css'

export function ScrollArea({
  children,
  horizontal = false,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  /** The content that scrolls. */
  children?: React.ReactNode
  /** Shows the scrollbar for sideways scrolling in place of the vertical one. */
  horizontal?: boolean
}) {
  return (
    <R.Root className="rx-scroll" {...props}>
      <R.Viewport tabIndex={0} className="rx-viewport">
        {children}
      </R.Viewport>
      <R.Scrollbar
        orientation={horizontal ? 'horizontal' : 'vertical'}
        className="rx-rail"
      >
        <R.Thumb />
      </R.Scrollbar>
    </R.Root>
  )
}
