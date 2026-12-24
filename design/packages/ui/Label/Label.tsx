import React from 'react'
import { Label as R } from 'radix-ui'
import './Label.css'
import '../Controls/Controls.css'

export function Label({
  children,
  ...props
}: React.ComponentProps<typeof R.Root> & {
  /** The label's text. Set `htmlFor` to the `id` of the control that it names. */
  children?: React.ReactNode
}) {
  return <R.Root className="rx-label" {...props}>{children}</R.Root>
}
