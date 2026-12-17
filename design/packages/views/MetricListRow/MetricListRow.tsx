import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './MetricListRow.css'

export function MetricListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Metric" className="metric-list-row"
    labels={['Measure', 'Value', 'Analyst', 'Unit', 'Sample time']} />
}
