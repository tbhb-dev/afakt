import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SpikeSessionPanelEntry.css'

export function SpikeSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Spike"
    className="rs-spike-session-panel-entry"
    labels={["Experiment","Investigator"]}
  />
}
