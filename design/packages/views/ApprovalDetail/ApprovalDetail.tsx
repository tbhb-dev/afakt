import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ApprovalDetail.css'

export function ApprovalDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-approval-detail"
      layout="detail"
      label="act"
      fields={["target", "approver", "digest", "expiry"]}
      action="Approve or reject"
      role="independent human approver"
    />
  )
}
