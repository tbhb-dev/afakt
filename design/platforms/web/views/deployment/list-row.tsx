import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
