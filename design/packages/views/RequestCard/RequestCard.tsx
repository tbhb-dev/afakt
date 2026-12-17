import React from 'react'
import { Card, type RecordData } from '@afakt/ui'

export function RequestCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Request" className="request-card"
    labels={['Subject', 'Requested action', 'Recipient', 'Variant', 'Request time']} />
}
