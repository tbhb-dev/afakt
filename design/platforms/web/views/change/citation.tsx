import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
