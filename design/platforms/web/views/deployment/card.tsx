import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function DeploymentCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-deployment-card"
      layout="card"
      label="target"
      fields={["observed digest", "operator"]}
    />
  )
}
