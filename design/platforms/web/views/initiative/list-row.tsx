import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function InitiativeListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Initiative" className="initiative-list-row"
    labels={['Outcome', 'Target', 'Owner', 'Baseline', 'Target date']} />
}
