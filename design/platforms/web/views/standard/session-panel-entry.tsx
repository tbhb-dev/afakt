import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function StandardSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Standard"
    className="rs-standard-session-panel-entry"
    labels={["Rule","Owner"]}
  />
}
