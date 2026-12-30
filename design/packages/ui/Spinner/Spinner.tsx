// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import React from 'react'
import './Spinner.css'

export function Spinner({ label, className }: {
  /** What's going on, such as "Refreshing". A screen reader always gets it. */
  label: string
  /** Adds a class to the root, to place it. */
  className?: string | undefined
}) {
  return (
    <span className={className ? `spinner ${className}` : 'spinner'}>
      <span className="spinner-ring" aria-hidden="true" />
      <span className="spinner-label">{label}</span>
    </span>
  )
}
