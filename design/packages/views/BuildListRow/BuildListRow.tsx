import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BuildListRow.css'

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
