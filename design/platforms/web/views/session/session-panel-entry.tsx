import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function SessionSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Session"
    className="rs-session-session-panel-entry"
    labels={["Current goal","Delegating person"]}
  />
}
