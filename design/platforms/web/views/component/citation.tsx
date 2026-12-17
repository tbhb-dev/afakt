import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function ComponentCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-component-citation"
      layout="citation"
      label="name"
      fields={["manifest revision"]}
    />
  )
}
