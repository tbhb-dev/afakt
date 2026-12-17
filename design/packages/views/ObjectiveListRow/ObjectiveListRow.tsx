import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './ObjectiveListRow.css'

export function ObjectiveListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Objective" className="objective-list-row"
    labels={['Outcome', 'Target', 'Owner', 'Period', 'Baseline date']} />
}
