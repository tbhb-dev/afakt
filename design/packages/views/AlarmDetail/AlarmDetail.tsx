import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AlarmDetail.css'

export function AlarmDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-alarm-detail"
      layout="detail"
      label="cause"
      fields={["priority", "responder", "time left", "onset time"]}
      action="Acknowledge"
      role="operator"
    />
  )
}
