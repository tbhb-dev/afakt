import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function DeploymentSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-deployment-session-panel-entry"
      layout="session-panel-entry"
      label="target"
      fields={["observed digest", "operator"]}
    />
  )
}
