import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function HostDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Host" className="host-detail"
    labels={['Name', 'Capacity', 'Operator', 'Last sample', 'Machine class']}
    action="Drain host" role="operator" />
}
