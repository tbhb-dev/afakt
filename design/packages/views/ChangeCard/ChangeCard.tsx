import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ChangeCard.css'

export function ChangeCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-change-card"
      layout="card"
      label="summary"
      fields={["risk class", "approver"]}
    />
  )
}
