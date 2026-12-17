import React from 'react'
import { Card, type RecordData } from '../record-surfaces'
import './card.css'

export function FeedbackCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Feedback" className="feedback-card"
    labels={['Summary', 'Reported effect', 'Triage owner', 'Channel', 'Received time']} />
}
