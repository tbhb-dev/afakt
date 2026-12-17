import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ApprovalCard.css'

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
