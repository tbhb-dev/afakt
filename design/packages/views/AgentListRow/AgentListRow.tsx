import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AgentListRow.css'

export function AgentListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-agent-list-row"
      layout="list-row"
      label="name"
      fields={["delegated scope", "model", "profile revision"]}
    />
  )
}
