import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function ChangeCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-change-card"
      layout="card"
      label="summary"
      fields={["risk class", "approver"]}
    />
  )
}
