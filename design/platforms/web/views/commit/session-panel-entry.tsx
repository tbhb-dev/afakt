import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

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
