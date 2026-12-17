import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function FeatureCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Feature" className="feature-card"
    labels={['Behavior', 'Acceptance criteria', 'Owner', 'User goal', 'Criteria revision']} />
}
