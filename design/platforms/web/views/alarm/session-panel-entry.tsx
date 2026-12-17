import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function AlarmSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-alarm-session-panel-entry"
      layout="session-panel-entry"
      label="cause"
      fields={["priority", "responder"]}
    />
  )
}
