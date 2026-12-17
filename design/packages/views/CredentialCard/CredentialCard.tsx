import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CredentialCard.css'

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
