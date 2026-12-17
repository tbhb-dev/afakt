import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function ReleaseDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Release" className="release-detail"
    labels={['Version', 'Destination results', 'Publisher', 'Artifact digest', 'Tag time']}
    action="Retry distribution" role="publisher" />
}
