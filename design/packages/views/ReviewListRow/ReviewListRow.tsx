import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './ReviewListRow.css'

export function ReviewListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Review" className="review-list-row"
    labels={['Summary', 'Verdict', 'Reviewer', 'Head revision', 'Submission time']} />
}
