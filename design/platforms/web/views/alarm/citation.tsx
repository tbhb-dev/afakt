import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './citation.css'

export function AlarmCitation(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-alarm-citation"
      layout="citation"
      label="cause"
      fields={["onset time"]}
    />
  )
}
