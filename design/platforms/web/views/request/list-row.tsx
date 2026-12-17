import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function RequestListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Request" className="request-list-row"
    labels={['Subject', 'Requested action', 'Recipient', 'Variant', 'Request time']} />
}
