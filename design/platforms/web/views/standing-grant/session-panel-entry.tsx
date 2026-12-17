import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function StandingGrantSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Standing grant"
    className="rs-standing-grant-session-panel-entry"
    labels={["Permitted act","Issuer"]}
  />
}
