import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function AuditEventSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-audit-event-session-panel-entry"
      layout="session-panel-entry"
      label="verb"
      fields={["target", "principal"]}
    />
  )
}
