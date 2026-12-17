import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CheckRunSessionPanelEntry.css'

export function CheckRunSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-check-run-session-panel-entry"
      layout="session-panel-entry"
      label="check name"
      fields={["conclusion", "provider"]}
    />
  )
}
