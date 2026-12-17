import React from 'react'
import { Detail, type ViewProps } from '../record-surfaces'
import './detail.css'

export function WorkflowDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Workflow"
    className="rs-workflow-detail"
    labels={["Current stage","Operator","Task queue","Definition version"]}
    action="Inspect history" role="reader"
  />
}
