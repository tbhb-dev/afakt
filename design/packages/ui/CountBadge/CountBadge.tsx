import React from 'react'
import './CountBadge.css'

export function CountBadge({ value, unit = '', fault = false }: {
  /** The count. */
  value: number
  /** The unit to put right after the count. With a unit, a count of 0 shows as a dash. */
  unit?: string
  /** Marks a count above 0 as a fault. */
  fault?: boolean
}) {
  return <span className="route-count" data-active={!!value} data-fault={fault && !!value}>
    {fault && value > 0 && '▲ '}{!value && unit ? '—' : value + unit}
  </span>
}
