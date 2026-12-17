import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function FlagListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Flag" className="flag-list-row"
    labels={['Key', 'Allocation', 'Maintainer', 'Fallback', 'Rule revision']} />
}
