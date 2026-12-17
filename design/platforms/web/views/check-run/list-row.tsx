import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function CheckRunListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-check-run-list-row"
      layout="list-row"
      label="check name"
      fields={["conclusion", "head revision", "attempt number"]}
    />
  )
}
