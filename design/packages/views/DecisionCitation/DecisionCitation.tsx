import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DecisionCitation.css'

export function DecisionCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-decision-citation"
      layout="citation"
      label="question"
      fields={["decision time"]}
    />
  )
}
