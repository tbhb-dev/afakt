import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function ChangeSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-change-session-panel-entry"
      layout="session-panel-entry"
      label="summary"
      fields={["risk class", "approver"]}
    />
  )
}
