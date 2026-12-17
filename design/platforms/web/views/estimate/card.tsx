import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function EstimateCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Estimate" className="estimate-card"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']} />
}
