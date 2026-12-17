import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DecisionSessionPanelEntry.css'

export function DecisionSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-decision-session-panel-entry"
      layout="session-panel-entry"
      label="question"
      fields={["answer", "decider"]}
    />
  )
}
