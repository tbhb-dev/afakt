import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './MilestoneSessionPanelEntry.css'

export function MilestoneSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Milestone" className="milestone-session-panel-entry"
    labels={['Title', 'Target date', 'Planner', 'Remaining scope', 'Baseline date']} />
}
