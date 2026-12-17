import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './PlanListRow.css'

export function PlanListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Plan" className="plan-list-row"
    labels={['Tracker title', 'Member progress', 'Planner', 'Startup deadline', 'Tracker node']} />
}
