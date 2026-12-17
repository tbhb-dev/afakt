import React from 'react'
import { Card, type RecordData } from '@afakt/ui'
import './IssueCard.css'

export function IssueCard({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <Card record={record} type="Issue" className="issue-card"
    labels={['Title', 'Status', 'Assignee', 'Readiness', 'Node ID']} />
}
