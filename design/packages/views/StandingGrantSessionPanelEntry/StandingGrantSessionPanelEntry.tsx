import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandingGrantSessionPanelEntry.css'

export function StandingGrantSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Standing grant"
    className="rs-standing-grant-session-panel-entry"
    labels={["Permitted act","Issuer"]}
  />
}
