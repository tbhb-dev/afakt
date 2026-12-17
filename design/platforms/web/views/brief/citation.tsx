import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
