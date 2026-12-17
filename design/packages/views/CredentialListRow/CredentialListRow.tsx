import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CredentialListRow.css'

export function CredentialListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-credential-list-row"
      layout="list-row"
      label="alias"
      fields={["expiry", "scope", "rotation time"]}
    />
  )
}
