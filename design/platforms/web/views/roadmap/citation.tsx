import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function RoadmapCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Roadmap" className="roadmap-citation"
    labels={['Title', 'Horizon', 'Planner', 'Sequence', 'Baseline date']} />
}
