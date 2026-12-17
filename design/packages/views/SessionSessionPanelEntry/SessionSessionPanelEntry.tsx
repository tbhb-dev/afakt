import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SessionSessionPanelEntry.css'

export function SessionSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Session"
    className="rs-session-session-panel-entry"
    labels={["Current goal","Delegating person"]}
  />
}
