import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandardSessionPanelEntry.css'

export function StandardSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Standard"
    className="rs-standard-session-panel-entry"
    labels={["Rule","Owner"]}
  />
}
