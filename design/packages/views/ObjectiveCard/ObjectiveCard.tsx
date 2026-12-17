import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './ObjectiveCard.css'

export function ObjectiveCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Objective" className="objective-card"
    labels={['Outcome', 'Target', 'Owner', 'Period', 'Baseline date']} />
}
