import React from 'react'
import { Citation, type RecordData } from '../record-surfaces'
import './citation.css'

export function FeedbackCitation({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Citation record={record} type="Feedback" className="feedback-citation"
    labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']} />
}
