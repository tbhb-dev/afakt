import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function FeatureCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Feature" className="feature-citation"
    labels={['Behavior', 'Acceptance criteria', 'Owner', 'User goal', 'Criteria revision']} />
}
