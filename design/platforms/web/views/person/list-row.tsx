import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function PersonListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Person" className="person-list-row"
    labels={['Display name', 'Role', 'Team', 'Scope', 'Identity key']} />
}
