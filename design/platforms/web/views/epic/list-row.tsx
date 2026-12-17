import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function EpicListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Epic" className="epic-list-row"
    labels={['Capability', 'Acceptance criteria', 'Owner', 'Child progress', 'Target date']} />
}
