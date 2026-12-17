import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function TaskSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Task"
    className="rs-task-session-panel-entry"
    labels={["Work slice","Assignee"]}
  />
}
