import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function HostCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Host" className="host-card"
    labels={['Name', 'Capacity', 'Operator', 'Last sample', 'Machine class']} />
}
