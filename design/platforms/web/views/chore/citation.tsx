import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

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
