import React from 'react'
import { Detail, type Snapshot } from '../record-surfaces'
import './detail.css'

export function IncidentDetail({ record }: { record: Snapshot & { forbidden?: boolean } }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} kind="Incident" href="#" className="incident-detail"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']}
    action="Record mitigation" role="responder" />
}
