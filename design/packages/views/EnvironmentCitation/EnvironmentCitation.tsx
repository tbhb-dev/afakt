import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './EnvironmentCitation.css'

export function EnvironmentCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-environment-citation"
      layout="citation"
      label="name"
      fields={["region"]}
    />
  )
}
