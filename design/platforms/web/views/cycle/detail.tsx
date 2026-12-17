import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function CycleDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-cycle-detail"
      layout="detail"
      label="name"
      fields={["date range", "planner", "capacity", "time zone"]}
      action="Select scope"
      role="planner"
    />
  )
}
