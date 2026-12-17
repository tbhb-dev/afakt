import React from 'react'
import { SessionPanelEntry, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './WorkflowSessionPanelEntry.css'

export function WorkflowSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Workflow"
    className="rs-workflow-session-panel-entry"
    labels={["Current stage","Operator"]}
  />
}
