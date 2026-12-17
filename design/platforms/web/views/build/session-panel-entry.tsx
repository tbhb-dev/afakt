import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function BuildSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-build-session-panel-entry"
      layout="session-panel-entry"
      label="branch"
      fields={["build key", "author agent"]}
    />
  )
}
