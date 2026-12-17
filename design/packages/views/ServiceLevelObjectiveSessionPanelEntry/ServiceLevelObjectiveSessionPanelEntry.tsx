import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './ServiceLevelObjectiveSessionPanelEntry.css'

export function ServiceLevelObjectiveSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Service level objective"
    className="rs-service-level-objective-session-panel-entry"
    labels={["Target","Service owner"]}
  />
}
