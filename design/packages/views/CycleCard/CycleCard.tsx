import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CycleCard.css'

export function CycleCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-cycle-card"
      layout="card"
      label="name"
      fields={["date range", "planner"]}
    />
  )
}
