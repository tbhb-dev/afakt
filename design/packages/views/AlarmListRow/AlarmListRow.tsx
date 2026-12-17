import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './AlarmListRow.css'

export function AlarmListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-alarm-list-row"
      layout="list-row"
      label="cause"
      fields={["priority", "time left", "onset time"]}
    />
  )
}
