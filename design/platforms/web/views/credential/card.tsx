import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function CredentialCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-credential-card"
      layout="card"
      label="alias"
      fields={["expiry", "custodian"]}
    />
  )
}
