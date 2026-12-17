import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
