import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function ImprovementCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Improvement" className="improvement-card"
    labels={['Prediction', 'SLO fault class', 'Maker', 'Measured rate', 'Trigger generation']} />
}
