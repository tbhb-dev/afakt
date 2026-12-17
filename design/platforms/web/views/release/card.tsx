import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function ReleaseCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Release" className="release-card"
    labels={['Version', 'Destination results', 'Publisher', 'Artifact digest', 'Tag time']} />
}
