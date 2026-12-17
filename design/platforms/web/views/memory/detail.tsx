import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function MemoryDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Memory" className="memory-detail"
    labels={['Summary', 'Source', 'Sponsor', 'Retention limit', 'Capture time']}
    action="Remove from recall" role="sponsor" />
}
