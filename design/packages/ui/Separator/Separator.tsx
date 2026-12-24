import React from 'react'
import { Separator as R } from 'radix-ui'
import './Separator.css'
import '../Controls/Controls.css'

export function Separator(props: React.ComponentProps<typeof R.Root> & {
  /** The direction of the line. Radix uses `horizontal` when it's not set. */
  orientation?: 'horizontal' | 'vertical'
  /** Hides the line from screen readers, for a line that only decorates. */
  decorative?: boolean
}) {
  return <R.Root className="rx-separator" {...props} />
}
