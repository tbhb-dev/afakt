import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
