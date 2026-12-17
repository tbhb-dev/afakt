import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ObjectiveCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Objective" className="objective-citation"
    labels={['Outcome', 'Target', 'Owner', 'Period', 'Baseline date']} />
}
