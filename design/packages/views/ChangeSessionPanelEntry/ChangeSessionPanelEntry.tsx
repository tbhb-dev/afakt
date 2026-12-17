import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChangeSessionPanelEntry.css'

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
