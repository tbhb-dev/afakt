import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function RepositoryListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Repository" className="repository-list-row"
    labels={['Name', 'Default branch', 'Owner', 'Visibility', 'Provider node']} />
}
