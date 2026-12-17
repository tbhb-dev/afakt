import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './PlanCard.css'

export function PlanCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Plan" className="plan-card"
    labels={['Tracker title', 'Member progress', 'Planner', 'Startup deadline', 'Tracker node']} />
}
