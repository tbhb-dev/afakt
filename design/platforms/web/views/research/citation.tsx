import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ResearchCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Research" className="research-citation"
    labels={['Question', 'Source summary', 'Investigator', 'Report', 'Source dates']} />
}
