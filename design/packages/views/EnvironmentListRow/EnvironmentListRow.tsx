import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './EnvironmentListRow.css'

export function EnvironmentListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-environment-list-row"
      layout="list-row"
      label="name"
      fields={["tier", "live version", "region"]}
    />
  )
}
