import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StatementSessionPanelEntry.css'

export function StatementSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Statement"
    className="rs-statement-session-panel-entry"
    labels={["Intent","Author"]}
  />
}
