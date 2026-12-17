import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChoreListRow.css'

export function ChoreListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-chore-list-row"
      layout="list-row"
      label="title"
      fields={["maintenance scope", "invariant", "base revision"]}
    />
  )
}
