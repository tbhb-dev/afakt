import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function MilestoneDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Milestone" className="milestone-detail"
    labels={['Title', 'Target date', 'Planner', 'Remaining scope', 'Baseline date']}
    action="Move target" role="planner" />
}
