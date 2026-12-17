import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CheckRunListRow.css'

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
