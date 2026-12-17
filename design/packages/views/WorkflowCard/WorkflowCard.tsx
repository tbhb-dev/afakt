import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './WorkflowCard.css'

export function WorkflowCard(props: ViewProps) {
  return <Card {...props}
    kind="Workflow"
    className="rs-workflow-card"
    labels={["Current stage","Operator"]}
  />
}
