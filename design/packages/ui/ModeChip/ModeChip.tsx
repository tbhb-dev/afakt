import React from 'react'
import './ModeChip.css'

export function ModeChip({ mode }: { mode: 'Automatic' | 'Held' | 'Manual' }) {
  return <span className="mode-chip">Mode · {mode}</span>
}
