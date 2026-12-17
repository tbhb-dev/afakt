import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './EpicCard.css'

export function EpicCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Epic" className="epic-card"
    labels={['Capability', 'Acceptance criteria', 'Owner', 'Child progress', 'Target date']} />
}
