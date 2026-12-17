import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
