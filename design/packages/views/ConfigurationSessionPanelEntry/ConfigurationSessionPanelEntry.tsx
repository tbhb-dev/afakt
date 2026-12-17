import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ConfigurationSessionPanelEntry.css'

export function ConfigurationSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-configuration-session-panel-entry"
      layout="session-panel-entry"
      label="name"
      fields={["safe diff", "maintainer"]}
    />
  )
}
