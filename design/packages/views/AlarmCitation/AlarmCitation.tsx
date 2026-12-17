import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AlarmCitation.css'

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
