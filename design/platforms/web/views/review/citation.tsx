import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function ReviewCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Review" className="review-citation"
    labels={['Summary', 'Verdict', 'Reviewer', 'Head revision', 'Submission time']} />
}
