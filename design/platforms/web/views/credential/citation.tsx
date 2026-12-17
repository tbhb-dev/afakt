import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
