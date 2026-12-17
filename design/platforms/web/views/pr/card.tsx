import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function PRCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="PR" className="pr-card"
    labels={['Title', 'Head revision', 'Author', 'Base branch', 'Provider number']} />
}
