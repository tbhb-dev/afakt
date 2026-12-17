import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
