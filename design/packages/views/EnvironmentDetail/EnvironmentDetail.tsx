import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './EnvironmentDetail.css'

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
