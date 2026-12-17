import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
