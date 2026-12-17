import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DecisionCard.css'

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
