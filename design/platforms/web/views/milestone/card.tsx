import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function MilestoneCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Milestone" className="milestone-card"
    labels={['Title', 'Target date', 'Planner', 'Remaining scope', 'Baseline date']} />
}
