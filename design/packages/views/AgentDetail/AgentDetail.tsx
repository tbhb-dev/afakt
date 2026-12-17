import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AgentDetail.css'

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
