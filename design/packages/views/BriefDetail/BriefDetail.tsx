import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BriefDetail.css'

export function BriefDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-brief-detail"
      layout="detail"
      label="goal"
      fields={["required output", "issuer", "run profile", "input digest"]}
      action="Prepare revision"
      role="issuer or delegated agent"
    />
  )
}
