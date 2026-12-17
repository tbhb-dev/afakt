import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function ImprovementSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Improvement" className="improvement-session-panel-entry"
    labels={['Prediction', 'SLO fault class', 'Maker', 'Measured rate', 'Trigger generation']} />
}
