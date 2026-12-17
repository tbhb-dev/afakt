import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './CheckRunCard.css'

export function CheckRunCard(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-check-run-card"
      layout="card"
      label="check name"
      fields={["conclusion", "provider"]}
    />
  )
}
