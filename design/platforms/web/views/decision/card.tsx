import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

export function DecisionCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-decision-card"
      layout="card"
      label="question"
      fields={["answer", "decider"]}
    />
  )
}
