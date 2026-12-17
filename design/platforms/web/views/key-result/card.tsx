import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function KeyResultCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Key result" className="key-result-card"
    labels={['Measure', 'Progress', 'Owner', 'Target', 'Score time']} />
}
