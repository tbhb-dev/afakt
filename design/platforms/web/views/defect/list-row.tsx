import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function DefectListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-defect-list-row"
      layout="list-row"
      label="summary"
      fields={["broken contract", "reproduction steps", "observed version"]}
    />
  )
}
