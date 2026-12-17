import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function RoadmapCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Roadmap" className="roadmap-card"
    labels={['Title', 'Horizon', 'Planner', 'Sequence', 'Baseline date']} />
}
