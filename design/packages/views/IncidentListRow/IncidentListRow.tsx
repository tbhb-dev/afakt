import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './IncidentListRow.css'

export function IncidentListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Incident" className="incident-list-row"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
