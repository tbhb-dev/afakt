import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function ApprovalCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-approval-citation"
      layout="citation"
      label="act"
      fields={["expiry"]}
    />
  )
}
