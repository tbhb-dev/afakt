import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
