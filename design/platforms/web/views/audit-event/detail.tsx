import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function AuditEventDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-audit-event-detail"
      layout="detail"
      label="verb"
      fields={["target", "principal", "outcome", "event time"]}
      action="Inspect receipt"
      role="auditor"
    />
  )
}
