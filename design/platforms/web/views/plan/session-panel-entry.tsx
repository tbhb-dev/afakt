import React from 'react'
import { SessionPanelEntry, type RecordData } from '../record-surfaces'
import './session-panel-entry.css'

export function PlanSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Plan" className="plan-session-panel-entry"
    labels={['Tracker title', 'Member progress', 'Planner', 'Startup deadline', 'Tracker node']} />
}
