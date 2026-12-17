import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function FlagCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Flag" className="flag-card"
    labels={['Key', 'Allocation', 'Maintainer', 'Fallback', 'Rule revision']} />
}
