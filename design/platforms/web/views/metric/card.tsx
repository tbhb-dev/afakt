import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function MetricCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Metric" className="metric-card"
    labels={['Measure', 'Value', 'Analyst', 'Unit', 'Sample time']} />
}
