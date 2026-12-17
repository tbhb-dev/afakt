import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function WorkflowCard(props: ViewProps) {
  return <Card {...props}
    kind="Workflow"
    className="rs-workflow-card"
    labels={["Current stage","Operator"]}
  />
}
