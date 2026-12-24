import React from 'react'
import { Progress as R } from 'radix-ui'
import './Progress.css'
import '../Controls/Controls.css'

export function Progress({
  value,
  max = 100,
  ...props
}: Omit<React.ComponentProps<typeof R.Root>, 'children'> & {
  /** The amount done, from 0 to `max`. Use `null` while the amount is unknown. */
  value?: number | null
  /** The amount that counts as complete. */
  max?: number
}) {
  return (
    <R.Root className="rx-progress" value={value} max={max} {...props}>
      <R.Indicator
        style={{ width: value == null ? '35%' : `${(100 * value) / max}%` }}
      />
    </R.Root>
  )
}
