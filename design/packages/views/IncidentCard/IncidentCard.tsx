import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './IncidentCard.css'

export function IncidentCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Incident" className="incident-card"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
