import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function PolicyCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={{ ...record, revision: record.revision && "Revision " + record.revision }} type="Policy" className="policy-citation"
    labels={['Name', 'Effect', 'Policy owner', 'Conditions', 'Revision']} />
}
