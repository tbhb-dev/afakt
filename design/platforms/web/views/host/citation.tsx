import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function HostCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Host" className="host-citation"
    labels={['Name', 'Capacity', 'Operator', 'Last sample', 'Machine class']} />
}
