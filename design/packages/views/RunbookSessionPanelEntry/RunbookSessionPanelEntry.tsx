import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunbookSessionPanelEntry.css'

export function RunbookSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Runbook"
    className="rs-runbook-session-panel-entry"
    labels={["Entry condition","Maintainer"]}
  />
}
