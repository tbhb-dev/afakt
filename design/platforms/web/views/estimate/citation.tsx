import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function EstimateCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Estimate" className="estimate-citation"
    labels={['Scope label', 'Value', 'Estimator', 'Unit', 'Scope revision']} />
}
