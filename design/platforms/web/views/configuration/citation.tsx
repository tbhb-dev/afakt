import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function ConfigurationCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-configuration-citation"
      layout="citation"
      label="name"
      fields={["revision digest"]}
    />
  )
}
