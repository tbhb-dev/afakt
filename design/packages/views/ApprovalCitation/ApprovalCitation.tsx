import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ApprovalCitation.css'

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
