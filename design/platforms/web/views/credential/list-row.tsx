import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
