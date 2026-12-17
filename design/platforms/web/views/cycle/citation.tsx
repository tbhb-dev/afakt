import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
