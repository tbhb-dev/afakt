import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AgentCard.css'

export function AgentCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-agent-card"
      layout="card"
      label="name"
      fields={["delegated scope", "sponsor"]}
    />
  )
}
