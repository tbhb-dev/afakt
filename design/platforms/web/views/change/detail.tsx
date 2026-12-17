import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function ChangeDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-change-detail"
      layout="detail"
      label="summary"
      fields={["risk class", "approver", "rollback plan", "dry run digest"]}
      action="Approve digest"
      role="authorized human approver"
    />
  )
}
