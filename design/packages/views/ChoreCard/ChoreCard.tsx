import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChoreCard.css'

export function ChoreCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-chore-card"
      layout="card"
      label="title"
      fields={["maintenance scope", "owner"]}
    />
  )
}
