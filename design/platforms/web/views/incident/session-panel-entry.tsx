import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function IncidentSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Incident" className="incident-session-panel-entry"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
