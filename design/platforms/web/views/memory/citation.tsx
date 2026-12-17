import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function MemoryCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Memory" className="memory-citation"
    labels={['Summary', 'Source', 'Sponsor', 'Retention limit', 'Capture time']} />
}
