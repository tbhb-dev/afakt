import React from 'react'
import { Citation, type RecordData } from '@afakt/ui'
import './MetricCitation.css'

export function MetricCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Metric" className="metric-citation"
    labels={['Measure', 'Value', 'Analyst', 'Unit', 'Sample time']} />
}
