import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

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
