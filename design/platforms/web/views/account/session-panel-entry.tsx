import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function AccountSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-account-session-panel-entry"
      layout="session-panel-entry"
      label="handle"
      fields={["quota", "custodian"]}
    />
  )
}
