import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function CycleSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-cycle-session-panel-entry"
      layout="session-panel-entry"
      label="name"
      fields={["date range", "planner"]}
    />
  )
}
