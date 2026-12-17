import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChoreCitation.css'

export function ChoreCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-chore-citation"
      layout="citation"
      label="title"
      fields={["base revision"]}
    />
  )
}
