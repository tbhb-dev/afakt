import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './InitiativeListRow.css'

export function InitiativeListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Initiative" className="initiative-list-row"
    labels={['Outcome', 'Target', 'Owner', 'Baseline', 'Target date']} />
}
