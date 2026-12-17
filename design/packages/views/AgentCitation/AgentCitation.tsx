import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AgentCitation.css'

export function AgentCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-agent-citation"
      layout="citation"
      label="name"
      fields={["profile revision"]}
    />
  )
}
