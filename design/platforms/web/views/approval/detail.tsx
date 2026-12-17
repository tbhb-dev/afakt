import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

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
