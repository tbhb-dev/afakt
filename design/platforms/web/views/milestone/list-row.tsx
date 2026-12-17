import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function MilestoneListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Milestone" className="milestone-list-row"
    labels={['Title', 'Target date', 'Planner', 'Remaining scope', 'Baseline date']} />
}
