import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './MemoryCard.css'

export function MemoryCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Memory" className="memory-card"
    labels={['Summary', 'Source', 'Sponsor', 'Retention limit', 'Capture time']} />
}
