import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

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
