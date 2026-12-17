import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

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
