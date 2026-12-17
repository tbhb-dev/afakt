import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
