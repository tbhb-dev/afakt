import React from 'react'
import { ListRow, type RecordData } from '../record-surfaces'
import './list-row.css'

export function FeedbackListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Feedback" className="feedback-list-row"
    labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']} />
}
