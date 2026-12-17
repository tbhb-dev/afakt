import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function ResearchSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Research" className="research-session-panel-entry"
    labels={['Question', 'Source summary', 'Investigator', 'Report', 'Source dates']} />
}
