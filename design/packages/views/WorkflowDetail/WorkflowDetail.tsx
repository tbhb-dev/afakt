import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './WorkflowDetail.css'

export function WorkflowDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Workflow"
    className="rs-workflow-detail"
    labels={["Current stage","Operator","Task queue","Definition version"]}
    action="Inspect history" role="reader"
  />
}
