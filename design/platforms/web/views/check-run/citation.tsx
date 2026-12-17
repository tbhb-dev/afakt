import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
