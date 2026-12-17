import React from 'react'
import { Citation, type RecordData } from '@afakt/ui'
import './ParkRecordCitation.css'

export function ParkRecordCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Park record" className="park-record-citation"
    labels={['Rule', 'Event key', 'Operator', 'Failure', 'Park time']} />
}
