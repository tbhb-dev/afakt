import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './list-row.css'

export function BriefListRow(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-brief-list-row"
      layout="list-row"
      label="goal"
      fields={["required output", "run profile", "input digest"]}
    />
  )
}
