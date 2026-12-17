import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function SpikeSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Spike"
    className="rs-spike-session-panel-entry"
    labels={["Experiment","Investigator"]}
  />
}
