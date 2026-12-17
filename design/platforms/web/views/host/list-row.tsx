import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function HostListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Host" className="host-list-row"
    labels={['Name', 'Capacity', 'Operator', 'Last sample', 'Machine class']} />
}
