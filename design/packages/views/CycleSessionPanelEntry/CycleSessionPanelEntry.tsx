import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CycleSessionPanelEntry.css'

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
