import React from 'react'
import { Avatar as R } from 'radix-ui'
import './Avatar.css'
import '../Controls/Controls.css'

export function Avatar({
  name,
  src,
  delayMs,
}: {
  name: string
  src?: string
  delayMs?: number
}) {
  return (
    <R.Root className="rx-avatar" role="img" aria-label={name}>
      <R.Image src={src} alt="" />
      <R.Fallback delayMs={delayMs}>
        {name
          .split(' ')
          .map((word) => word[0])
          .join('')}
      </R.Fallback>
    </R.Root>
  )
}
