import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DesignCitation.css'

export function DesignCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-design-citation"
      layout="citation"
      label="title"
      fields={["revision"]}
    />
  )
}
