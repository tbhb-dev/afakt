import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './BriefListRow.css'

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
