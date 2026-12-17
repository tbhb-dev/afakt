import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function PRListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="PR" className="pr-list-row"
    labels={['Title', 'Head revision', 'Author', 'Base branch', 'Provider number']} />
}
