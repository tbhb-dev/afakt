import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CredentialSessionPanelEntry.css'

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
