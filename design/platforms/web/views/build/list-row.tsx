import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function BuildListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-build-list-row"
      layout="list-row"
      label="branch"
      fields={["build key", "part count", "attempt number"]}
    />
  )
}
