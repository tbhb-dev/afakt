import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function EpicCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Epic" className="epic-citation"
    labels={['Capability', 'Acceptance criteria', 'Owner', 'Child progress', 'Target date']} />
}
