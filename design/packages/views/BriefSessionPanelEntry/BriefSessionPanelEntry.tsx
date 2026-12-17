import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BriefSessionPanelEntry.css'

export function BriefSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-brief-session-panel-entry"
      layout="session-panel-entry"
      label="goal"
      fields={["required output", "issuer"]}
    />
  )
}
