import React from 'react'
import { Card, type RecordData } from '../record-surfaces'

export function ReviewCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Review" className="review-card"
    labels={['Summary', 'Verdict', 'Reviewer', 'Head revision', 'Submission time']} />
}
