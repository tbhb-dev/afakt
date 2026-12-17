import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function AgentDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-agent-detail"
      layout="detail"
      label="name"
      fields={["delegated scope", "sponsor", "model", "profile revision"]}
      action="Withdraw delegation"
      role="delegating person"
    />
  )
}
