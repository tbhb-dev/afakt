import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AuditEventCitation.css'

export function AuditEventCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-audit-event-citation"
      layout="citation"
      label="verb"
      fields={["event time"]}
    />
  )
}
