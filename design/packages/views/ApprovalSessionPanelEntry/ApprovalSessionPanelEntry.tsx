import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ApprovalSessionPanelEntry.css'

export function ApprovalSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-approval-session-panel-entry"
      layout="session-panel-entry"
      label="act"
      fields={["target", "approver"]}
    />
  )
}
