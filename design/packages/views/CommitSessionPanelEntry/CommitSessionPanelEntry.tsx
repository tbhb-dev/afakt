import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CommitSessionPanelEntry.css'

export function CommitSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-commit-session-panel-entry"
      layout="session-panel-entry"
      label="subject"
      fields={["hash", "author"]}
    />
  )
}
