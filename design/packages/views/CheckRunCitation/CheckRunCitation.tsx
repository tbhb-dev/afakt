import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CheckRunCitation.css'

export function CheckRunCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-check-run-citation"
      layout="citation"
      label="check name"
      fields={["attempt number"]}
    />
  )
}
