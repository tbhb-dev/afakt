import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function EnvironmentDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-environment-detail"
      layout="detail"
      label="name"
      fields={["tier", "operator", "live version", "region"]}
      action="Inspect rollout"
      role="reader"
    />
  )
}
