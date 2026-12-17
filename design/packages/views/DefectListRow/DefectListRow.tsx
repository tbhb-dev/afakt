import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DefectListRow.css'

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
