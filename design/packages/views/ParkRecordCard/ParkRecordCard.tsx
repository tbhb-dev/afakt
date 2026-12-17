import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './ParkRecordCard.css'

export function ParkRecordCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Park record" className="park-record-card"
    labels={['Rule', 'Event key', 'Operator', 'Failure', 'Park time']} />
}
