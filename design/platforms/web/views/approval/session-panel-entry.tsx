import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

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
