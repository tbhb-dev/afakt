import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DefectSessionPanelEntry.css'

export function DefectSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-defect-session-panel-entry"
      layout="session-panel-entry"
      label="summary"
      fields={["broken contract", "owner"]}
    />
  )
}
