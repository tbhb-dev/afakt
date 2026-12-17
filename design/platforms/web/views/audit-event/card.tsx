import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function AuditEventCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-audit-event-card"
      layout="card"
      label="verb"
      fields={["target", "principal"]}
    />
  )
}
