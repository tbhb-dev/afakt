import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CredentialCitation.css'

export function CredentialCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-credential-citation"
      layout="citation"
      label="alias"
      fields={["rotation time"]}
    />
  )
}
