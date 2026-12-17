import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function ImprovementListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Improvement" className="improvement-list-row"
    labels={['Prediction', 'SLO fault class', 'Maker', 'Measured rate', 'Trigger generation']} />
}
