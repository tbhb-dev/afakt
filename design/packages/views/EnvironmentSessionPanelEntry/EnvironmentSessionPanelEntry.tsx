import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './EnvironmentSessionPanelEntry.css'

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
