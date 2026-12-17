import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function DecisionDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-decision-detail"
      layout="detail"
      label="question"
      fields={["answer", "decider", "undo", "decision time"]}
      action="Record answer"
      role="human decider"
    />
  )
}
