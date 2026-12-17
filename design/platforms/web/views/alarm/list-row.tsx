import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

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
