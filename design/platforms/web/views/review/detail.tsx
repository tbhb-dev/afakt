import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function ReviewDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Review" className="review-detail"
    labels={['Summary', 'Verdict', 'Reviewer', 'Head revision', 'Submission time']}
    action="Submit verdict" role="assigned reviewer or review agent" />
}
