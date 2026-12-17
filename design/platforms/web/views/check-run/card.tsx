import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './card.css'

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
