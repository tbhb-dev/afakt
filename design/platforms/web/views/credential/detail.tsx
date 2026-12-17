import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function CredentialDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-credential-detail"
      layout="detail"
      label="alias"
      fields={["expiry", "custodian", "scope", "rotation time"]}
      action="Request rotation"
      role="custodian"
    />
  )
}
