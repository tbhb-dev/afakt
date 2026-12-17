import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './RoadmapDetail.css'

export function RoadmapDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Roadmap" className="roadmap-detail"
    labels={['Title', 'Horizon', 'Planner', 'Sequence', 'Baseline date']}
    action="Reorder outcomes" role="planner" />
}
