import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function PersonCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Person" className="person-card"
    labels={['Display name', 'Role', 'Team', 'Scope', 'Identity key']} />
}
