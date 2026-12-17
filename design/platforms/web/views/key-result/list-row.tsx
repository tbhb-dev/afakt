import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function KeyResultListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Key result" className="key-result-list-row"
    labels={['Measure', 'Progress', 'Owner', 'Target', 'Score time']} />
}
