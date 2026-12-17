import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
