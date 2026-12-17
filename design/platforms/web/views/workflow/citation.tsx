import React from 'react'
import { Citation, type ViewProps } from '../record-surfaces'
import './citation.css'

export function WorkflowCitation(props: ViewProps) {
  return <Citation {...props}
    kind="Workflow"
    className="rs-workflow-citation"
    labels={["Definition version"]}
  />
}
