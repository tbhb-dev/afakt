import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function RunbookSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Runbook"
    className="rs-runbook-session-panel-entry"
    labels={["Entry condition","Maintainer"]}
  />
}
