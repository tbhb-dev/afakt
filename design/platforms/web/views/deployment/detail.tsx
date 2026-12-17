import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function DeploymentDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-deployment-detail"
      layout="detail"
      label="target"
      fields={["observed digest", "operator", "desired digest", "rollout time"]}
      action="Verify target"
      role="operator"
    />
  )
}
