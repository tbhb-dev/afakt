import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AuditEventDetail.css'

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
