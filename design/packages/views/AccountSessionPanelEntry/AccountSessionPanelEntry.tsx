import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AccountSessionPanelEntry.css'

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
