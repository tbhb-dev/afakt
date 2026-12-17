import React from 'react'
import { Citation, type RecordData } from '@afakt/ui'
import './PlanCitation.css'

export function PlanCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Plan" className="plan-citation"
    labels={['Tracker title', 'Member progress', 'Planner', 'Startup deadline', 'Tracker node']} />
}
