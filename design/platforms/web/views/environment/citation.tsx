import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function EnvironmentCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-environment-citation"
      layout="citation"
      label="name"
      fields={["region"]}
    />
  )
}
