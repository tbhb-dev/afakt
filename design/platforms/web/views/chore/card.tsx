import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
