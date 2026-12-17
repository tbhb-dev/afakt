import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function BuildCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-build-citation"
      layout="citation"
      label="branch"
      fields={["attempt number"]}
    />
  )
}
