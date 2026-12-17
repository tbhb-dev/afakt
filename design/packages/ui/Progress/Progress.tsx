import React from 'react'
import { Progress as R } from 'radix-ui'
import './Progress.css'
import '../Controls/Controls.css'

export function Progress({
  value,
  max = 100,
  ...props
}: React.ComponentProps<typeof R.Root>) {
  return (
    <R.Root className="rx-progress" value={value} max={max} {...props}>
      <R.Indicator
        style={{ width: value == null ? '35%' : `${(100 * value) / max}%` }}
      />
    </R.Root>
  )
}
