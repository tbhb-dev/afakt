import React from 'react'
import { Avatar as R } from 'radix-ui'
import './Avatar.css'
import '../Controls/Controls.css'

export function Avatar({
  name,
  src,
  delayMs,
}: {
  /** The person's name. It names the image, and its initials show when there is no image. */
  name: string
  /** The image's address. */
  src?: string
  /** The milliseconds to wait before showing the initials, so that they don't flash while the image loads. */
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
