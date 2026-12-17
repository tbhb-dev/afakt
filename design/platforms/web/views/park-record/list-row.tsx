import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function ParkRecordListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Park record" className="park-record-list-row"
    labels={['Rule', 'Event key', 'Operator', 'Failure', 'Park time']} />
}
