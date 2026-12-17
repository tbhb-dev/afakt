import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChoreSessionPanelEntry.css'

export function ChoreSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-chore-session-panel-entry"
      layout="session-panel-entry"
      label="title"
      fields={["maintenance scope", "owner"]}
    />
  )
}
