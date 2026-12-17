import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './EstimateCard.css'

export function EstimateCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Estimate" className="estimate-card"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']} />
}
