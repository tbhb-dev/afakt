import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DecisionListRow.css'

export function DecisionListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-decision-list-row"
      layout="list-row"
      label="question"
      fields={["answer", "undo", "decision time"]}
    />
  )
}
