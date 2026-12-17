import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function InitiativeCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Initiative" className="initiative-citation"
    labels={['Outcome', 'Target', 'Owner', 'Baseline', 'Target date']} />
}
