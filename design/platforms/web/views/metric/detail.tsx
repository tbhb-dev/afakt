import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function MetricDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Metric" className="metric-detail"
    labels={['Measure', 'Value', 'Analyst', 'Unit', 'Sample time']}
    action="Inspect contributors" role="reader" />
}
