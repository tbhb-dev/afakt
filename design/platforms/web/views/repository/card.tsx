import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function RepositoryCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Repository" className="repository-card"
    labels={['Name', 'Default branch', 'Owner', 'Visibility', 'Provider node']} />
}
