import React from 'react'
import { SessionPanelEntry, type ViewProps } from '../record-surfaces'
import './session-panel-entry.css'

export function WorkflowSessionPanelEntry(props: ViewProps) {
  return <SessionPanelEntry {...props}
    kind="Workflow"
    className="rs-workflow-session-panel-entry"
    labels={["Current stage","Operator"]}
  />
}
