import React from 'react'
import { Detail, type RecordData } from '@afakt/ui'
import './RequestDetail.css'

export function RequestDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Request" className="request-detail"
    labels={['Subject', 'Requested action', 'Recipient', 'Variant', 'Request time']}
    action="Fulfill request" role="designated recipient" />
}
