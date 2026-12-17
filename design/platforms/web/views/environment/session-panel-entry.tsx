import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function EnvironmentSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-environment-session-panel-entry"
      layout="session-panel-entry"
      label="name"
      fields={["tier", "operator"]}
    />
  )
}
