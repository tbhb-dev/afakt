import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function PlanDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Plan" className="plan-detail"
    labels={['Tracker title', 'Member progress', 'Planner', 'Startup deadline', 'Tracker node']}
    action="Request admission" role="planner" />
}
