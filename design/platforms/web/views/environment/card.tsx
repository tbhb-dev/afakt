import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function EnvironmentCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-environment-card"
      layout="card"
      label="name"
      fields={["tier", "operator"]}
    />
  )
}
