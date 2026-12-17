import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './EnvironmentCard.css'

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
