import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function RunSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Run"
    className="rs-run-session-panel-entry"
    labels={["Stage","Agent"]}
  />
}
