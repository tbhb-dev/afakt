import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CycleCitation.css'

export function CycleCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-cycle-citation"
      layout="citation"
      label="name"
      fields={["time zone"]}
    />
  )
}
