import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function AuditEventListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-audit-event-list-row"
      layout="list-row"
      label="verb"
      fields={["target", "outcome", "event time"]}
    />
  )
}
