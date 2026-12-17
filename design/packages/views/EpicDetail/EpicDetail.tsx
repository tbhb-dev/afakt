import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './EpicDetail.css'

export function EpicDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Epic" className="epic-detail"
    labels={['Capability', 'Acceptance criteria', 'Owner', 'Child progress', 'Target date']}
    action="Accept capability" role="owner" />
}
