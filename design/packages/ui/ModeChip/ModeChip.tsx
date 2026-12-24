import React from 'react'
import './ModeChip.css'

export function ModeChip({ mode }: {
  /** Who or what operates the thing now. */
  mode: 'Automatic' | 'Held' | 'Manual'
}) {
  return <span className="mode-chip">Mode · {mode}</span>
}
