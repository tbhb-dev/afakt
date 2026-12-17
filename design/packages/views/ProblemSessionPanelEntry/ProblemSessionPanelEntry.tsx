import React from 'react'
import { SessionPanelEntry, type RecordData } from '@afakt/ui'
import './ProblemSessionPanelEntry.css'

export function ProblemSessionPanelEntry({ record }: { record: RecordData }) {
  if (record.forbidden) return <span>Unavailable</span>
  return <SessionPanelEntry record={record} type="Problem" className="problem-session-panel-entry"
    labels={['Summary', 'Cause', 'Investigator', 'Workaround', 'Last recurrence']} />
}
