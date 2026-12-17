import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './HostListRow.css'

export function HostListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Host" className="host-list-row"
    labels={['Name', 'Capacity', 'Operator', 'Last sample', 'Machine class']} />
}
