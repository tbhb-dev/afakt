import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ReleaseCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Release" className="release-citation"
    labels={['Version', 'Destination results', 'Publisher', 'Artifact digest', 'Tag time']} />
}
