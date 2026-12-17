import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DeploymentCard.css'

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
