import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ImprovementCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Improvement" className="improvement-citation"
    labels={['Prediction', 'SLO fault class', 'Maker', 'Measured rate', 'Trigger generation']} />
}
