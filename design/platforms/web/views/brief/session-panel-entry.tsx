import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function BriefSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-brief-session-panel-entry"
      layout="session-panel-entry"
      label="goal"
      fields={["required output", "issuer"]}
    />
  )
}
