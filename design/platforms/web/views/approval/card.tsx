import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function ApprovalCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-approval-card"
      layout="card"
      label="act"
      fields={["target", "approver"]}
    />
  )
}
