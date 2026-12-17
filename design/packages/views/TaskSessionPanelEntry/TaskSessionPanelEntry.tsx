import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './TaskSessionPanelEntry.css'

export function TaskSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Task"
    className="rs-task-session-panel-entry"
    labels={["Work slice","Assignee"]}
  />
}
