import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function PRCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="PR" className="pr-citation"
    labels={['Title', 'Head revision', 'Author', 'Base branch', 'Provider number']} />
}
