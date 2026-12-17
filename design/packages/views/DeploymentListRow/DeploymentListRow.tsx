import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DeploymentListRow.css'

export function DeploymentListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-deployment-list-row"
      layout="list-row"
      label="target"
      fields={["observed digest", "desired digest", "rollout time"]}
    />
  )
}
