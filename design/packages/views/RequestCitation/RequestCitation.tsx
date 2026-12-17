import React from 'react'
import { Citation, type RecordData } from '@afakt/ui'
import './RequestCitation.css'

export function RequestCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Request" className="request-citation"
    labels={['Subject', 'Requested action', 'Recipient', 'Variant', 'Request time']} />
}
