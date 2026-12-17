import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './IncidentDetail.css'

export function IncidentDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Incident" className="incident-detail"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']}
    action="Record mitigation" role="responder" />
}
