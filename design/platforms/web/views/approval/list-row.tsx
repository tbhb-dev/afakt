import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function ApprovalListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-approval-list-row"
      layout="list-row"
      label="act"
      fields={["target", "digest", "expiry"]}
    />
  )
}
