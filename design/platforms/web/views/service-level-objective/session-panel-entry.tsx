import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function ServiceLevelObjectiveSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Service level objective"
    className="rs-service-level-objective-session-panel-entry"
    labels={["Target","Service owner"]}
  />
}
