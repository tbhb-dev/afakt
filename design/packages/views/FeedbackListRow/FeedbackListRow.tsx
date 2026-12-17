import React from 'react'
import { ListRow, type RecordData } from '@afakt/ui'
import './FeedbackListRow.css'

export function FeedbackListRow({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <ListRow record={record} type="Feedback" className="feedback-list-row"
    labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']} />
}
