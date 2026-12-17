import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AuditEventSessionPanelEntry.css'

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
