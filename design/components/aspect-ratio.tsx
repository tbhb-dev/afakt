import React from 'react'
import { AspectRatio as R } from 'radix-ui'
import './aspect-ratio.css'
import '../_lib/controls.css'

export function AspectRatio({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
  return <R.Root className="rx-ratio" {...props} />
}
