import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './IncidentSessionPanelEntry.css'

export function IncidentSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Incident" className="incident-session-panel-entry"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
