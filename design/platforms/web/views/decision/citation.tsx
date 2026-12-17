import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
