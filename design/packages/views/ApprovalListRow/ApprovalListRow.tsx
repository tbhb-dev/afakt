import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ApprovalListRow.css'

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
