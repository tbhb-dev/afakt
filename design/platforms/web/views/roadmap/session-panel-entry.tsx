import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function RoadmapSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Roadmap" className="roadmap-session-panel-entry"
    labels={['Title', 'Horizon', 'Planner', 'Sequence', 'Baseline date']} />
}
