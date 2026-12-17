import React from 'react'
import { Citation, type RecordData } from '@afakt/ui'
import './KeyResultCitation.css'

export function KeyResultCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Key result" className="key-result-citation"
    labels={['Measure', 'Progress', 'Owner', 'Target', 'Score time']} />
}
