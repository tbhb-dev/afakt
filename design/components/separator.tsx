import React from 'react'
import { Separator as R } from 'radix-ui'
import './separator.css'
import '../_lib/controls.css'

export function Separator(props: React.ComponentProps<typeof R.Root>) {
  return <R.Root className="rx-separator" {...props} />
}
