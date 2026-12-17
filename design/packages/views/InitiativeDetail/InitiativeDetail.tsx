import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './InitiativeDetail.css'

export function InitiativeDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Initiative" className="initiative-detail"
    labels={['Outcome', 'Target', 'Owner', 'Baseline', 'Target date']}
    action="Add epic" role="planner" />
}
