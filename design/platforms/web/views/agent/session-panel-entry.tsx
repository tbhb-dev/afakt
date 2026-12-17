import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function AgentSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-agent-session-panel-entry"
      layout="session-panel-entry"
      label="name"
      fields={["delegated scope", "sponsor"]}
    />
  )
}
