import React from 'react'
import { Label as R } from 'radix-ui'
import './label.css'
import '../_lib/controls.css'

export function Label({
  children,
  ...props
}: React.ComponentProps<typeof R.Root>) {
  return <R.Root className="rx-label" {...props} />
}
