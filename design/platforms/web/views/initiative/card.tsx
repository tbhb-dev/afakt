import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function InitiativeCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Initiative" className="initiative-card"
    labels={['Outcome', 'Target', 'Owner', 'Baseline', 'Target date']} />
}
