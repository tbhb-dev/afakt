import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChangeCitation.css'

export function ChangeCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-change-citation"
      layout="citation"
      label="summary"
      fields={["dry run digest"]}
    />
  )
}
