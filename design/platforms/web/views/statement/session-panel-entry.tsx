import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function StatementSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Statement"
    className="rs-statement-session-panel-entry"
    labels={["Intent","Author"]}
  />
}
