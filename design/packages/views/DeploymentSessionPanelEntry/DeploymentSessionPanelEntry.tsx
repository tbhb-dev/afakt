import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DeploymentSessionPanelEntry.css'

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
