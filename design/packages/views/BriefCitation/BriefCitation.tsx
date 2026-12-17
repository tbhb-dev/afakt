import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BriefCitation.css'

export function BriefCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-brief-citation"
      layout="citation"
      label="goal"
      fields={["input digest"]}
    />
  )
}
