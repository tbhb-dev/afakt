import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function IncidentListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Incident" className="incident-list-row"
    labels={['Summary', 'Impact', 'Responder', 'Next action', 'Onset time']} />
}
