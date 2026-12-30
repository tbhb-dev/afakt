// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import React from 'react'
import './ContentSkeleton.css'

export function ContentSkeleton({ className }: {
  /** Adds a class to the root, to place it. */
  className?: string | undefined
}) {
  return (
    <div className={className ? `content-skeleton ${className}` : 'content-skeleton'} aria-hidden="true">
      <span />
      <span />
      <span />
    </div>
  )
}
