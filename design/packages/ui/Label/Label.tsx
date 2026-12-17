import React from 'react'
import { Label as R } from 'radix-ui'
import './Label.css'
import '../Controls/Controls.css'

export function Label({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
  return <R.Root className="rx-label" {...props}>{children}</R.Root>
}
