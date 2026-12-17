import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CycleDetail.css'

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
