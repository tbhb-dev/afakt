import React from 'react'
import { AspectRatio as R } from 'radix-ui'
import './AspectRatio.css'
import '../Controls/Controls.css'

export function AspectRatio({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
  return <R.Root className="rx-ratio" {...props}>{children}</R.Root>
}
