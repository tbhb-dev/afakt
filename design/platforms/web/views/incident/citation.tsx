import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function IncidentCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Incident" className="incident-citation"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
