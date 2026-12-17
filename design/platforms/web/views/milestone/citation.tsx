import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function MilestoneCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Milestone" className="milestone-citation"
    labels={['Title', 'Target date', 'Planner', 'Remaining scope', 'Baseline date']} />
}
