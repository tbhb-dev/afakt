import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function CredentialSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-credential-session-panel-entry"
      layout="session-panel-entry"
      label="alias"
      fields={["expiry", "custodian"]}
    />
  )
}
