import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BuildCitation.css'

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
