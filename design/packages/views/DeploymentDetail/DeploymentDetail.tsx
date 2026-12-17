import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DeploymentDetail.css'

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
