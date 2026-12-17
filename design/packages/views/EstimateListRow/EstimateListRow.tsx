import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './EstimateListRow.css'

export function EstimateListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Estimate" className="estimate-list-row"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']} />
}
