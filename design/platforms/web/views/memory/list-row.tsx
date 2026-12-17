import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function MemoryListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Memory" className="memory-list-row"
    labels={['Summary', 'Source', 'Sponsor', 'Retention limit', 'Capture time']} />
}
