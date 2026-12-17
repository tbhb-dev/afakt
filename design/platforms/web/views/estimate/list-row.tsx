import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function EstimateListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Estimate" className="estimate-list-row"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']} />
}
