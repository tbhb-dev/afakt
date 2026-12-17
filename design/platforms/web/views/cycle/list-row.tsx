import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function CycleListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-cycle-list-row"
      layout="list-row"
      label="name"
      fields={["date range", "capacity", "time zone"]}
    />
  )
}
