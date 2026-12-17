import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
