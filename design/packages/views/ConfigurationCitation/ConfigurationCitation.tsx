import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ConfigurationCitation.css'

export function ConfigurationCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-configuration-citation"
      layout="citation"
      label="name"
      fields={["revision digest"]}
    />
  )
}
