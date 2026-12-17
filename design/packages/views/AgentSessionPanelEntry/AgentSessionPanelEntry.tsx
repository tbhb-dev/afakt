import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AgentSessionPanelEntry.css'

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
