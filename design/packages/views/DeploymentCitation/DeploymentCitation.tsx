import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DeploymentCitation.css'

export function DeploymentCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-deployment-citation"
      layout="citation"
      label="target"
      fields={["rollout time"]}
    />
  )
}
