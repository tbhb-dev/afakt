import React from 'react'
import { Citation, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './WorkflowCitation.css'

export function WorkflowCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Workflow"
    className="rs-workflow-citation"
    labels={["Definition version"]}
  />
}
