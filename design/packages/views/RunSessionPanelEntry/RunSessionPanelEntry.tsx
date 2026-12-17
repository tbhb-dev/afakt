import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunSessionPanelEntry.css'

export function RunSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Run"
    className="rs-run-session-panel-entry"
    labels={["Stage","Agent"]}
  />
}
