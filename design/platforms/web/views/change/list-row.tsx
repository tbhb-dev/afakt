import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
