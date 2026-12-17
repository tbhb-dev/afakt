import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AlarmSessionPanelEntry.css'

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
