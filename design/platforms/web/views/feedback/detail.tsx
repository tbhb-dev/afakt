import React from 'react'
import { Detail, type RecordData } from '../record-surfaces'
import './detail.css'

export function FeedbackDetail({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Detail record={record} type="Feedback" className="feedback-detail"
    labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']}
    action="Link issue" role="triage owner" />
}
