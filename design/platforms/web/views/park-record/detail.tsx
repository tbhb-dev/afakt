import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function ParkRecordDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Park record" className="park-record-detail"
    labels={['Rule', 'Event key', 'Operator', 'Failure', 'Park time']}
    action="Retry rule" role="operator" />
}
