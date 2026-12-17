import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './PolicyCard.css'

export function PolicyCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Policy" className="policy-card"
    labels={['Name', 'Effect', 'Policy owner', 'Conditions', 'Revision']} />
}
