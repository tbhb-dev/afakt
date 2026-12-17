import React from 'react'
import './CountBadge.css'

export function CountBadge({ value, unit = '', fault = false }: { value: number; unit?: string; fault?: boolean }) {
  return <span className="route-count" data-active={!!value} data-fault={fault && !!value}>
    {fault && value > 0 && '▲ '}{!value && unit ? '—' : value + unit}
  </span>
}
