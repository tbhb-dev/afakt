import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function CheckRunSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-check-run-session-panel-entry"
      layout="session-panel-entry"
      label="check name"
      fields={["conclusion", "provider"]}
    />
  )
}
