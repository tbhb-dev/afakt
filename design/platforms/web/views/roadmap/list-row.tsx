import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function RoadmapListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Roadmap" className="roadmap-list-row"
    labels={['Title', 'Horizon', 'Planner', 'Sequence', 'Baseline date']} />
}
