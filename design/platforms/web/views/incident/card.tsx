import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function IncidentCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Incident" className="incident-card"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
