import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
