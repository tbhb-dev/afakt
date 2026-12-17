import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChangeListRow.css'

export function ChangeListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-change-list-row"
      layout="list-row"
      label="summary"
      fields={["risk class", "rollback plan", "dry run digest"]}
    />
  )
}
