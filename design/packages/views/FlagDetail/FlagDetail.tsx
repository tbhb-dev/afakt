import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './FlagDetail.css'

export function FlagDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Flag" className="flag-detail"
    labels={['Key', 'Allocation', 'Maintainer', 'Fallback', 'Rule revision']}
    action="Propose rollout" role="maintainer" />
}
