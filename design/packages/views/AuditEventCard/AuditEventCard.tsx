import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AuditEventCard.css'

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
