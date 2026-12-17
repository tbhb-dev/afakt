import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function ResearchCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Research" className="research-card"
    labels={['Question', 'Source summary', 'Investigator', 'Report', 'Source dates']} />
}
